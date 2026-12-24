// Compares the Blood SDK with the Go SDK. Nothing leaves this machine.
//
// The Blood program in this directory makes every call against a local server. The server answers with
// replies built from the Go SDK's own types. Each recorded request is turned back into Go arguments and
// sent through the Go SDK, and both requests must match. Both SDKs must also read the same reply.
package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	openrouter "github.com/OpenRouterTeam/go-sdk"
	"github.com/OpenRouterTeam/go-sdk/retry"
)

// Round 0 fills every field. Round 1 leaves out all it can. The others pick other enum values and union members.
const rounds = 8

// Differences we accept, by pattern. Each must happen, so a stale line fails the run.
var intended = map[string]string{
	`^Credits\.GetCreditPurchasesSetupGuide: never called`:           "The same document as ListCreditsPurchasesSetup.",
	`^buy_credits: header Payment-Authorization: "Payment x" and ""`: "The Go SDK cannot send the payment.",
	`^\w+: header Authorization: "Bearer compat-key" and ""`:         "Public calls. The Blood client sends its key anyway.",
	`: body\.input\[\]\.id: only in Go, $`:                           "The Go type for a kept message has an ID, and Go sends it empty.",
	`^chat: reply\.choices\[\]\.message\.content: `:                  "Blood joins the text of a list of parts.",
}

// Reply values that would test something else. A failed response fails in Blood on purpose, for example.
var fixed = map[string]string{"OpenResponsesResult.Status": "completed"}

// Unions where Blood always gets the first member. Other file shapes need a `provider` parameter, and
// text embeddings need another `encoding_format`.
var firstOnly = regexp.MustCompile(`^(Embedding|\w+Response|\w+ResponseBody)$`)

// Defaults in the Go types, as "name=value". Go sends them, and Blood leaves them to the server.
var defaults = map[string]bool{}
var defaultTag = regexp.MustCompile(`(?:default|const):"([^"]*)"[^` + "`" + `]*(?:json:"([^",]+)|name=([^",]+))`)

type operation struct {
	resource, name, method, path string
	params                       []string
	status                       int
	call                         reflect.Value
}

func (o operation) label() string { return o.resource + "." + o.name }

type exchange struct {
	call        string
	round       int
	op          *operation
	method, url string
	header      http.Header
	body        []byte
	reply       reply
}

type reply struct {
	status int
	kind   string
	body   []byte
	events int
}

var enums = map[string][]string{}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// ---- What the Go SDK offers

var success = regexp.MustCompile(`StatusCode == (2\d\d)`)

func readSource(dir string) (map[string][]string, map[string]int) {
	params, statuses := map[string][]string{}, map[string]int{}
	files := token.NewFileSet()
	parse := func(pattern string, visit func(*ast.File, []byte)) {
		names, err := filepath.Glob(filepath.Join(dir, pattern))
		check(err)
		for _, name := range names {
			source, err := os.ReadFile(name)
			check(err)
			file, err := parser.ParseFile(files, name, source, 0)
			check(err)
			visit(file, source)
		}
	}
	parse("*.go", func(file *ast.File, source []byte) {
		for _, d := range file.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok || f.Recv == nil || !f.Name.IsExported() {
				continue
			}
			star, ok := f.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			key := star.X.(*ast.Ident).Name + "." + f.Name.Name
			for _, p := range f.Type.Params.List {
				for _, n := range p.Names {
					params[key] = append(params[key], n.Name)
				}
			}
			body := source[files.Position(f.Pos()).Offset:files.Position(f.End()).Offset]
			if m := success.FindSubmatch(body); m != nil {
				statuses[key], _ = strconv.Atoi(string(m[1]))
			}
		}
	})
	for _, pkg := range []string{"components", "operations"} {
		parse("models/"+pkg+"/*.go", func(file *ast.File, source []byte) {
			for _, m := range defaultTag.FindAllSubmatch(source, -1) {
				defaults[string(m[2])+string(m[3])+"="+string(m[1])] = true
			}
			for _, d := range file.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.CONST {
					continue
				}
				for _, s := range g.Specs {
					v := s.(*ast.ValueSpec)
					kind, ok := v.Type.(*ast.Ident)
					if !ok || len(v.Values) != 1 {
						continue
					}
					if lit, ok := v.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						word, _ := strconv.Unquote(lit.Value)
						enums[pkg+"."+kind.Name] = append(enums[pkg+"."+kind.Name], word)
					}
				}
			}
		})
	}
	return params, statuses
}

func operations(sdk *openrouter.OpenRouter, dir string) []*operation {
	params, statuses := readSource(dir)
	file, err := os.Open("docs/operations.csv")
	check(err)
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	check(err)
	var out []*operation
	for _, row := range rows[1:] {
		service := reflect.ValueOf(sdk)
		for _, part := range strings.Split(row[0], ".") {
			service = service.Elem().FieldByName(part)
		}
		call := service.MethodByName(row[1])
		if !call.IsValid() {
			check(fmt.Errorf("the Go SDK has no %s.%s", row[0], row[1]))
		}
		key := service.Type().Elem().Name() + "." + row[1]
		out = append(out, &operation{row[0], row[1], row[2], row[3], params[key], statuses[key], call})
	}
	return out
}

// find picks the operation for a request. A fixed path wins over one with parameters.
func find(all []*operation, method, path, contentType string) *operation {
	var best *operation
	fewest := 99
	for _, op := range all {
		want := op.path
		if !strings.HasPrefix(want, "/api/") {
			want = "/api/v1" + want
		}
		a, b := strings.Split(want, "/"), strings.Split(path, "/")
		if op.method != method || len(a) != len(b) {
			continue
		}
		wild := 0
		for i := range a {
			if strings.HasPrefix(a[i], "{") {
				wild++
			} else if a[i] != b[i] {
				wild = 99
			}
		}
		form := strings.HasPrefix(contentType, "multipart/")
		if strings.HasSuffix(op.name, "Multipart") != form && op.resource == "STT" && method == "POST" {
			continue
		}
		if op.resource == "Beta.Responses" {
			continue // Same request as Responses.Send. Compared separately.
		}
		if wild < fewest {
			best, fewest = op, wild
		}
	}
	return best
}

// ---- Replies made from Go types

type builder struct{ round int }

func (b builder) pick(n int) int {
	if b.round < 2 {
		return 0
	}
	return (b.round - 1) % n
}

func (b builder) minimal() bool { return b.round == 1 }

var (
	timeType = reflect.TypeOf(time.Time{})
	rawType  = reflect.TypeOf(json.RawMessage{})
)

func (b builder) fill(v reflect.Value, depth int) {
	t := v.Type()
	if t == timeType {
		v.Set(reflect.ValueOf(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
		return
	}
	switch t.Kind() {
	case reflect.Pointer:
		if t.Elem().Kind() == reflect.Struct && t.Elem().PkgPath() == "math/big" {
			v.Set(reflect.New(t.Elem()))
			return
		}
		v.Set(reflect.New(t.Elem()))
		b.fill(v.Elem(), depth+1)
	case reflect.Struct:
		if t.PkgPath() != "" && strings.HasSuffix(t.PkgPath(), "/types") {
			check(json.Unmarshal([]byte(`"2026-01-02"`), v.Addr().Interface()))
			return
		}
		members := unionMembers(t)
		if len(members) > 0 {
			// A stream is not JSON, and a self-containing member would never end.
			m := members[b.pick(len(members))]
			if depth > 12 || firstOnly.MatchString(t.Name()) {
				m = members[0]
			}
			b.fill(v.Field(m), depth+1)
			return
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			tag := f.Tag.Get("json")
			optional := strings.Contains(tag, "omitempty") || strings.Contains(tag, "omitzero")
			if tag == "-" || f.Type.Kind() == reflect.Func {
				continue
			}
			if f.Tag.Get("additionalProperties") != "" {
				continue
			}
			if (b.minimal() || depth > 10) && (optional || f.Type.Kind() == reflect.Pointer) {
				continue
			}
			if f.Name == "Error" && strings.HasPrefix(t.Name(), "ChatStream") {
				continue // Ends the stream on purpose.
			}
			b.fill(v.Field(i), depth+1)
			if word, ok := fixed[t.Name()+"."+f.Name]; ok {
				v.Field(i).SetString(word)
			}
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(t))
		if t.Key().Kind() == reflect.Bool { // OptionalNullable
			inner := reflect.New(t.Elem()).Elem()
			if !b.minimal() {
				b.fill(inner, depth+1)
			}
			v.SetMapIndex(reflect.ValueOf(true), inner)
			return
		}
		if !b.minimal() && depth < 11 {
			key, inner := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
			b.fill(key, depth+1)
			b.fill(inner, depth+1)
			v.SetMapIndex(key, inner)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(t, 0, 1))
		if t.Elem().Kind() == reflect.Uint8 {
			v.SetBytes([]byte("x"))
			return
		}
		if !b.minimal() && depth < 11 {
			inner := reflect.New(t.Elem()).Elem()
			b.fill(inner, depth+1)
			v.Set(reflect.Append(v, inner))
		}
	case reflect.Interface:
		v.Set(reflect.ValueOf("any"))
	case reflect.String:
		pkg := t.PkgPath()[strings.LastIndex(t.PkgPath(), "/")+1:]
		if words := enums[pkg+"."+t.Name()]; len(words) > 0 {
			v.SetString(words[b.pick(len(words))])
		} else {
			v.SetString("text")
		}
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Float64:
		v.SetFloat(1.5)
	case reflect.Bool:
		v.SetBool(true)
	default:
		check(fmt.Errorf("cannot fill %s", t))
	}
}

func unionMembers(t reflect.Type) []int {
	var out []int
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Tag.Get("union") == "member" && !strings.HasPrefix(t.Field(i).Type.Elem().Name(), "EventStream[") {
			out = append(out, i)
		}
	}
	return out
}

func makeReply(op *operation, round int, streaming bool) reply {
	out := reply{status: op.status, kind: "application/json"}
	b := builder{round}
	t := op.call.Type()
	if t.NumOut() == 1 {
		return out
	}
	result := t.Out(0)
	if result.Kind() == reflect.Interface { // io.ReadCloser
		out.kind = "application/octet-stream"
		if op.resource == "TTS" {
			out.kind = "audio/mpeg"
		}
		if op.resource == "VideoGeneration" {
			out.kind = "video/mp4"
		}
		out.body = []byte{0, 255, 10, 128}
		return out
	}
	result = result.Elem()
	if result.Kind() == reflect.String {
		out.kind, out.body = "text/markdown", []byte("# Guide")
		return out
	}
	if f, ok := result.FieldByName("Result"); ok {
		result = f.Type
	}
	if streaming {
		f, ok := result.FieldByName("EventStream")
		if !ok {
			check(fmt.Errorf("%s does not stream", op.label()))
		}
		out.kind = "text/event-stream"
		out.events, out.body = eventBody(b, f.Type)
		return out
	}
	v := reflect.New(result)
	b.fill(v.Elem(), 0)
	body, err := json.Marshal(v.Interface())
	check(err)
	out.body = body
	return out
}

// eventBody sends one event of every type, then the one that ends the stream.
func eventBody(b builder, streamType reflect.Type) (int, []byte) {
	value, _ := streamType.MethodByName("Value")
	event := value.Type.Out(0).Elem()
	target := event
	wrapped, inData := event.FieldByName("Data")
	if inData {
		target = wrapped.Type
		if target.Kind() == reflect.Pointer {
			target = target.Elem()
		}
	}
	kinds := 1
	if target.Kind() == reflect.Struct && len(unionMembers(target)) > 0 {
		kinds = len(unionMembers(target))
	}
	var events [][]byte
	var last []byte
	for k := 0; k < kinds; k++ {
		v := reflect.New(target)
		if kinds > 1 {
			b.fill(v.Elem().Field(unionMembers(target)[k]), 1)
		} else {
			b.fill(v.Elem(), 0)
		}
		text, err := json.Marshal(v.Interface())
		check(err)
		var kind struct {
			Type  string          `json:"type"`
			Error json.RawMessage `json:"error"`
		}
		check(json.Unmarshal(text, &kind))
		switch {
		case kind.Type == "response.completed":
			last = text
		case kind.Type == "response.failed" || kind.Type == "error" || kind.Type == "response.incomplete":
			// These end the stream early on purpose.
		default:
			events = append(events, text)
		}
	}
	if last != nil {
		events = append(events, last)
	}
	var body bytes.Buffer
	for _, e := range events {
		fmt.Fprintf(&body, "data: %s\n\n", e)
	}
	body.WriteString("data: [DONE]\n\n")
	return len(events), body.Bytes()
}

// ---- Sending the recorded request through the Go SDK

type recorder struct {
	reply  reply
	method string
	url    *url.URL
	header http.Header
	body   []byte
	calls  int
}

func (r *recorder) Do(req *http.Request) (*http.Response, error) {
	r.calls++
	r.method, r.url, r.header = req.Method, req.URL, req.Header.Clone()
	if req.Body != nil {
		r.body, _ = io.ReadAll(req.Body)
	}
	return &http.Response{StatusCode: r.reply.status, Header: http.Header{"Content-Type": {r.reply.kind}}, Body: io.NopCloser(bytes.NewReader(r.reply.body)), Request: req}, nil
}

func plain(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", "[", "", "]", "").Replace(s))
}

type inputs struct {
	values map[string][]string // Path, query and header values by plain name.
	body   []byte
	form   *multipart.Form
}

func newInputs(e *exchange) (*inputs, error) {
	in := &inputs{values: map[string][]string{}, body: e.body}
	u, err := url.Parse(e.url)
	if err != nil {
		return nil, err
	}
	want := e.op.path
	if !strings.HasPrefix(want, "/api/") {
		want = "/api/v1" + want
	}
	parts := strings.Split(u.EscapedPath(), "/")
	for i, name := range strings.Split(want, "/") {
		if strings.HasPrefix(name, "{") {
			value, err := url.PathUnescape(parts[i])
			if err != nil {
				return nil, err
			}
			in.values[plain(strings.Trim(name, "{}"))] = []string{value}
		}
	}
	for name, value := range u.Query() {
		in.values[plain(name)] = value
	}
	for _, name := range []string{"Idempotency-Key", "X-Openrouter-Metadata", "Payment-Authorization"} {
		if v := e.header.Get(name); v != "" {
			in.values[plain(name)] = []string{v}
		}
	}
	kind, extra, _ := mime.ParseMediaType(e.header.Get("Content-Type"))
	switch kind {
	case "multipart/form-data":
		if in.form, err = multipart.NewReader(bytes.NewReader(e.body), extra["boundary"]).ReadForm(1 << 20); err != nil {
			return nil, err
		}
	case "application/x-www-form-urlencoded":
		fields, err := url.ParseQuery(string(e.body))
		if err != nil {
			return nil, err
		}
		in.form = &multipart.Form{Value: fields}
	}
	return in, nil
}

var security = regexp.MustCompile(`Security$`)

// argument builds one Go argument from the recorded request.
func (in *inputs) argument(t reflect.Type, name string) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	if security.MatchString(t.Name()) {
		v.Field(0).SetString("Bearer compat-key")
		return v, nil
	}
	if values, ok := in.values[plain(name)]; ok {
		return v, setText(v, values)
	}
	target := v
	if t.Kind() == reflect.Pointer {
		if t.Elem().Kind() != reflect.Struct {
			return v, nil
		}
		target = reflect.New(t.Elem()).Elem()
		v.Set(target.Addr())
	}
	if target.Kind() != reflect.Struct {
		return v, nil
	}
	if in.form != nil {
		return v, in.fillForm(target)
	}
	parts := false
	for i := 0; i < target.NumField(); i++ {
		tag := target.Type().Field(i).Tag
		for _, key := range []string{"queryParam", "pathParam", "header"} {
			_, wire, ok := strings.Cut(tag.Get(key), "name=")
			if !ok {
				continue
			}
			parts = true
			if values, ok := in.values[plain(wire)]; ok {
				if err := setText(target.Field(i), values); err != nil {
					return v, fmt.Errorf("%s: %w", wire, err)
				}
			}
		}
		if tag.Get("request") != "" {
			parts = true
			if err := json.Unmarshal(in.body, target.Field(i).Addr().Interface()); err != nil {
				return v, err
			}
		}
	}
	if parts {
		return v, nil
	}
	if len(in.body) == 0 {
		return v, nil
	}
	return v, json.Unmarshal(in.body, target.Addr().Interface())
}

func (in *inputs) fillForm(target reflect.Value) error {
	for i := 0; i < target.NumField(); i++ {
		f := target.Type().Field(i)
		tag := f.Tag.Get("multipartForm")
		_, name, _ := strings.Cut(tag, "name=")
		if tag == "" {
			_, name, _ = strings.Cut(f.Tag.Get("form"), "name=")
		}
		if strings.HasPrefix(tag, "file") {
			for _, files := range in.form.File {
				file, err := files[0].Open()
				if err != nil {
					return err
				}
				data, _ := io.ReadAll(file)
				inner := target.Field(i)
				if inner.Kind() == reflect.Pointer {
					inner.Set(reflect.New(inner.Type().Elem()))
					inner = inner.Elem()
				}
				inner.FieldByName("FileName").SetString(files[0].Filename)
				inner.FieldByName("Content").Set(reflect.ValueOf(data))
			}
			continue
		}
		if values, ok := in.form.Value[name]; ok && name != "" {
			if err := setText(target.Field(i), values); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func setText(v reflect.Value, values []string) error {
	t := v.Type()
	switch {
	case t.Kind() == reflect.Pointer:
		v.Set(reflect.New(t.Elem()))
		return setText(v.Elem(), values)
	case t.Kind() == reflect.Map && t.Key().Kind() == reflect.Bool:
		inner := reflect.New(t.Elem()).Elem()
		if err := setText(inner, values); err != nil {
			return err
		}
		v.Set(reflect.MakeMap(t))
		v.SetMapIndex(reflect.ValueOf(true), inner)
		return nil
	case t.Kind() == reflect.Slice:
		for _, one := range values {
			inner := reflect.New(t.Elem()).Elem()
			if err := setText(inner, []string{one}); err != nil {
				return err
			}
			v.Set(reflect.Append(v, inner))
		}
		return nil
	case t.Kind() == reflect.String:
		quoted, _ := json.Marshal(values[0])
		return json.Unmarshal(quoted, v.Addr().Interface())
	}
	if json.Unmarshal([]byte(values[0]), v.Addr().Interface()) == nil {
		return nil
	}
	quoted, _ := json.Marshal(values[0])
	return json.Unmarshal(quoted, v.Addr().Interface())
}

// replay sends the request through the Go SDK and returns what differs.
func replay(sdk *openrouter.OpenRouter, r *recorder, e *exchange) []string {
	in, err := newInputs(e)
	if err != nil {
		return []string{"unreadable request: " + err.Error()}
	}
	*r = recorder{reply: e.reply}
	t := e.op.call.Type()
	args := []reflect.Value{reflect.ValueOf(context.Background())}
	for i := 1; i < t.NumIn()-1; i++ {
		arg, err := in.argument(t.In(i), e.op.params[i])
		if err != nil {
			return []string{fmt.Sprintf("Go cannot hold %s: %v", e.op.params[i], err)}
		}
		args = append(args, arg)
	}
	for _, arg := range args[1:] {
		options.sent(arg)
	}
	out := e.op.call.Call(args)
	var problems []string
	if err, ok := out[len(out)-1].Interface().(error); ok && err != nil {
		problems = append(problems, "Go fails: "+err.Error())
	} else if e.reply.events > 0 {
		problems = append(problems, readEvents(out[0].Elem().FieldByName("EventStream"), e.reply.events)...)
	}
	if r.calls != 1 {
		return append(problems, fmt.Sprintf("Go sent %d requests", r.calls))
	}
	return append(problems, compare(e, r)...)
}

func readEvents(stream reflect.Value, want int) []string {
	got := 0
	for stream.MethodByName("Next").Call(nil)[0].Bool() {
		got++
	}
	if err, ok := stream.MethodByName("Err").Call(nil)[0].Interface().(error); ok && err != nil {
		return []string{"Go stream fails: " + err.Error()}
	}
	if got != want {
		return []string{fmt.Sprintf("Go read %d of %d events", got, want)}
	}
	return nil
}

// ---- Comparing

func compare(e *exchange, r *recorder) []string {
	var out []string
	u, _ := url.Parse(e.url)
	if e.method != r.method {
		out = append(out, "method: "+e.method+" and "+r.method)
	}
	// Go does not escape a slash inside an ID, so compare the plain text.
	if u.Path != r.url.Path {
		out = append(out, "path: "+u.EscapedPath()+" and "+r.url.EscapedPath())
	}
	out = append(out, differ("query", toAny(u.Query()), toAny(r.url.Query()))...)
	// The Go SDK takes a referer and a title but never sends them.
	for _, name := range []string{"Authorization", "Idempotency-Key", "X-Openrouter-Metadata", "Payment-Authorization"} {
		if e.header.Get(name) != r.header.Get(name) {
			out = append(out, fmt.Sprintf("header %s: %q and %q", name, e.header.Get(name), r.header.Get(name)))
		}
	}
	x, xs, _ := mime.ParseMediaType(e.header.Get("Content-Type"))
	y, ys, _ := mime.ParseMediaType(r.header.Get("Content-Type"))
	if x != y {
		return append(out, "content type: "+x+" and "+y)
	}
	return append(out, differ("body", decodeBody(x, xs, e.body), decodeBody(y, ys, r.body))...)
}

func toAny(v any) any {
	text, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(text, &out)
	return out
}

func decodeBody(kind string, extra map[string]string, body []byte) any {
	switch kind {
	case "multipart/form-data":
		form, err := multipart.NewReader(bytes.NewReader(body), extra["boundary"]).ReadForm(1 << 20)
		if err != nil {
			return "bad form: " + err.Error()
		}
		out := map[string]any{}
		for name, values := range form.Value {
			var structured any
			if json.Unmarshal([]byte(values[0]), &structured) == nil {
				out[name] = structured
			} else {
				out[name] = values[0]
			}
		}
		for name, files := range form.File {
			file, _ := files[0].Open()
			data, _ := io.ReadAll(file)
			out[name] = map[string]any{"name": files[0].Filename, "data": string(data)}
		}
		return out
	case "application/x-www-form-urlencoded":
		fields, _ := url.ParseQuery(string(body))
		return toAny(fields)
	case "":
		return nil
	}
	var out any
	if err := json.Unmarshal(body, &out); err != nil {
		return "bad JSON: " + string(body)
	}
	return out
}

// differ lists each place where Blood's value (a) and Go's value (b) are not the same.
func differ(at string, a, b any) []string {
	x, ok := a.(map[string]any)
	y, ok2 := b.(map[string]any)
	if ok && ok2 {
		var out []string
		for k := range x {
			if _, found := y[k]; !found {
				out = append(out, at+"."+k+": only in Blood")
			} else {
				out = append(out, differ(at+"."+k, x[k], y[k])...)
			}
		}
		for k := range y {
			if _, found := x[k]; !found && !isDefault(k, y[k]) {
				out = append(out, fmt.Sprintf("%s.%s: only in Go, %v", at, k, y[k]))
			}
		}
		return out
	}
	p, ok := a.([]any)
	q, ok2 := b.([]any)
	if ok && ok2 && len(p) == len(q) {
		var out []string
		for i := range p {
			out = append(out, differ(at+"[]", p[i], q[i])...)
		}
		return out
	}
	if sameValue(a, b) {
		return nil
	}
	return []string{fmt.Sprintf("%s: %v and %v", at, a, b)}
}

func isDefault(name string, value any) bool {
	if list, ok := value.([]any); ok && len(list) == 1 {
		value = list[0]
	}
	if value == nil {
		return defaults[name+"=null"]
	}
	return defaults[fmt.Sprintf("%s=%v", name, value)]
}

// sameValue treats two spellings of one moment as equal.
func sameValue(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	x, ok := a.(string)
	y, ok2 := b.(string)
	if !ok || !ok2 {
		return false
	}
	p, err := time.Parse(time.RFC3339, x)
	q, err2 := time.Parse(time.RFC3339, y)
	return err == nil && err2 == nil && p.Equal(q)
}

// decoded checks that every value Blood read is in the reply. Blood may skip fields it does not offer.
func decoded(at string, blood, sent any) []string {
	switch x := blood.(type) {
	case nil:
		return nil
	case map[string]any:
		y, ok := sent.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: %v and %v", at, blood, sent)}
		}
		var out []string
		for k, v := range x {
			if k == "headers" && at == "reply" {
				continue
			}
			if _, found := y[k]; !found && v != nil {
				out = append(out, fmt.Sprintf("%s.%s: %v is not in the reply", at, k, v))
			} else {
				out = append(out, decoded(at+"."+k, v, y[k])...)
			}
		}
		return out
	case []any:
		y, ok := sent.([]any)
		if !ok || len(x) != len(y) {
			return []string{fmt.Sprintf("%s: %v and %v", at, blood, sent)}
		}
		var out []string
		for i := range x {
			out = append(out, decoded(at+"[]", x[i], y[i])...)
		}
		return out
	}
	if reflect.DeepEqual(blood, sent) {
		return nil
	}
	return []string{fmt.Sprintf("%s: %v and %v", at, blood, sent)}
}

func checkDecoded(line string, body []byte) []string {
	if line == "" {
		return nil
	}
	var got, sent any
	if json.Unmarshal([]byte(line), &got) != nil {
		return []string{"Blood printed bad JSON"}
	}
	check(json.Unmarshal(body, &sent))
	best := decoded("reply", got, sent)
	if whole, ok := sent.(map[string]any); ok {
		for _, key := range []string{"data", "endpoints"} {
			if inner, ok := whole[key]; ok {
				if other := decoded("reply", got, inner); len(other) < len(best) {
					best = other
				}
			}
		}
	}
	return best
}

// ---- Running

var options, fields = gaps{}, gaps{}

func main() {
	where, err := exec.Command("go", "-C", "tests/compat", "list", "-m", "-f", "{{.Dir}}", "github.com/OpenRouterTeam/go-sdk").Output()
	check(err)
	r := &recorder{}
	sdk := openrouter.New(openrouter.WithClient(r), openrouter.WithSecurity("compat-key"),
		openrouter.WithHTTPReferer("https://example.org"), openrouter.WithRetryConfig(retry.Config{Strategy: "none"}))
	all := operations(sdk, strings.TrimSpace(string(where)))

	var lock sync.Mutex
	var log []*exchange
	seen := map[string]int{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	go http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		lock.Lock()
		defer lock.Unlock()
		name := req.Header.Get("X-Title")
		e := &exchange{call: name, round: seen[name], method: req.Method, url: req.URL.String(), header: req.Header, body: body}
		seen[name]++
		e.op = find(all, req.Method, req.URL.EscapedPath(), req.Header.Get("Content-Type"))
		log = append(log, e)
		if e.op == nil {
			w.WriteHeader(404)
			return
		}
		e.reply = makeReply(e.op, e.round, bytes.Contains(body, []byte(`"stream":true`)))
		w.Header().Set("Content-Type", e.reply.kind)
		w.WriteHeader(e.reply.status)
		w.Write(e.reply.body)
	}))

	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	program := exec.Command(".blood/compat", port, strconv.Itoa(rounds))
	program.Env = []string{} // The program needs no secrets.
	var printed bytes.Buffer
	program.Stderr = &printed
	check(program.Run())

	problems := map[string][]int{}
	note := func(call string, round int, text string) {
		if len(text) > 300 {
			text = text[:300] + "..."
		}
		key := call + ": " + text
		problems[key] = append(problems[key], round)
	}
	lines, counts := map[string][]string{}, map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(printed.String()), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			note("output", 0, line)
			continue
		}
		round := counts[parts[0]]
		counts[parts[0]]++
		if parts[1] != "ok" {
			note(parts[0], round, "Blood fails: "+parts[2])
			parts[2] = ""
		}
		lines[parts[0]] = append(lines[parts[0]], parts[2])
	}
	covered := map[string]bool{}
	for _, e := range log {
		if e.op == nil {
			note(e.call, e.round, "no Go operation for "+e.method+" "+e.url)
			continue
		}
		covered[e.op.label()] = true
		for _, p := range replay(sdk, r, e) {
			note(e.call, e.round, p)
		}
		if e.op.label() == "Responses.Send" {
			for _, op := range all {
				if op.resource == "Beta.Responses" {
					twin := *e
					twin.op = op
					covered[op.label()] = true
					for _, p := range replay(sdk, r, &twin) {
						note(e.call+" (beta)", e.round, p)
					}
				}
			}
		}
		if printed := lines[e.call]; e.round < len(printed) && e.reply.kind == "application/json" {
			var got, sent any
			if json.Unmarshal([]byte(printed[e.round]), &got) == nil && json.Unmarshal(e.reply.body, &sent) == nil {
				fields.read(e.op.label(), got, sent)
			}
			for _, p := range checkDecoded(printed[e.round], e.reply.body) {
				note(e.call, e.round, p)
			}
		}
	}
	for name, n := range counts {
		if seen[name] != n {
			note(name, 0, fmt.Sprintf("%d calls made %d requests", n, seen[name]))
		}
	}
	for _, op := range all {
		if !covered[op.label()] {
			note(op.label(), 0, "never called")
		}
	}

	for _, key := range options.missing() {
		fmt.Println("option", key)
	}
	for _, key := range fields.missing() {
		fmt.Println("field", key)
	}
	accepted := map[string]bool{}
	var bad []string
	for text := range problems {
		known := false
		for pattern := range intended {
			if regexp.MustCompile(pattern).MatchString(text) {
				accepted[pattern], known = true, true
			}
		}
		if !known {
			bad = append(bad, fmt.Sprintf("%q %v", text, problems[text]))
		}
	}
	for pattern := range intended {
		if !accepted[pattern] {
			bad = append(bad, "no longer true, remove it: "+pattern)
		}
	}
	sort.Strings(bad)
	for _, line := range bad {
		fmt.Println(line)
	}
	fmt.Printf("%d of %d operations, %d calls, %d requests compared, %d accepted differences\n", len(covered), len(all), len(counts), len(log), len(intended))
	if len(bad) > 0 {
		os.Exit(1)
	}
}
