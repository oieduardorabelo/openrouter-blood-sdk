// One request per handle. libcurl owns no Blood memory between calls.
#include <curl/curl.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <pthread.h>

typedef struct {
    CURL *easy;
    CURLM *multi;
    struct curl_slist *headers;
    int attached, paused, done, error;
    size_t used;
    unsigned char bytes[4 * CURL_MAX_WRITE_SIZE];
} Request;

static pthread_once_t once = PTHREAD_ONCE_INIT;
static CURLcode init_result;
static void init(void) { init_result = curl_global_init(CURL_GLOBAL_DEFAULT); }

static size_t receive(char *data, size_t size, size_t count, void *ctx) {
    Request *r = ctx;
    size_t n = size * count;
    if (n > sizeof(r->bytes) - r->used) {
        r->paused = 1;
        return CURL_WRITEFUNC_PAUSE;
    }
    memcpy(r->bytes + r->used, data, n);
    r->used += n;
    return n;
}

void or_http_close(Request *r) {
    if (!r) return;
    if (r->attached) curl_multi_remove_handle(r->multi, r->easy);
    if (r->easy) curl_easy_cleanup(r->easy);
    if (r->multi) curl_multi_cleanup(r->multi);
    curl_slist_free_all(r->headers);
    free(r);
}

static int header(Request *r, const char *s) {
    struct curl_slist *list = curl_slist_append(r->headers, s);
    if (!list) return 0;
    r->headers = list;
    return 1;
}

Request *or_http_open(const char *method, size_t m, const char *url, size_t n, const char *headers, size_t h,
                      const char *body, size_t b, uint64_t timeout) {
    pthread_once(&once, init);
    if (init_result || !n || memchr(url, 0, n) || (h && memchr(headers, 0, h))) return NULL;
    Request *r = calloc(1, sizeof(*r));
    if (!r) return NULL;
    char *address = strndup(url, n);
    char *lines = h ? strndup(headers, h) : NULL;
    r->easy = curl_easy_init();
    r->multi = curl_multi_init();
    if (!address || (h && !lines) || !r->easy || !r->multi) goto bad;
    char *rest = lines;
    while (rest) {
        char *line = strsep(&rest, "\n");
        if (*line && !header(r, line)) goto bad;
    }
#define SET(key, value) if (curl_easy_setopt(r->easy, CURLOPT_##key, value)) goto bad
    SET(URL, address);
    SET(NOSIGNAL, 1L);
    SET(TIMEOUT_MS, (long)timeout);
    SET(WRITEFUNCTION, receive);
    SET(WRITEDATA, r);
    SET(USERAGENT, "openrouter-blood/0.1");
    SET(ACCEPT_ENCODING, "");
    int post = m == 4 && !memcmp(method, "POST", 4);
    if (!post && !(m == 3 && !memcmp(method, "GET", 3))) {
        char verb[16] = {0};
        if (m >= sizeof(verb)) goto bad;
        memcpy(verb, method, m);
        SET(CUSTOMREQUEST, verb);
    }
    /* No 100-continue wait for large bodies, and no default form type for an empty POST. */
    if (!header(r, "Expect:") || (!b && !header(r, "Content-Type:"))) goto bad;
    if (post || b) {
        SET(POSTFIELDSIZE_LARGE, (curl_off_t)b);
        SET(COPYPOSTFIELDS, b ? body : "");
    }
    SET(HTTPHEADER, r->headers);
    if (curl_multi_add_handle(r->multi, r->easy)) goto bad;
    r->attached = 1;
    free(lines);
    free(address);
    return r;
bad:
    free(lines);
    free(address);
    or_http_close(r);
    return NULL;
}

// Tells the caller to check for cancellation and read again. curl codes stay above -1000.
#define PENDING -1000
#define POLL_MS 50

// Return available bytes before reporting a terminal connection error.
int64_t or_http_read(Request *r, unsigned char *out, size_t cap) {
    if (r->paused && !r->used) {
        r->paused = 0;
        if (curl_easy_pause(r->easy, CURLPAUSE_CONT)) return -1;
    }
    if (!r->used && !r->done) {
        int running, left, ready;
        if (curl_multi_perform(r->multi, &running)) return -1;
        CURLMsg *msg;
        while ((msg = curl_multi_info_read(r->multi, &left))) {
            if (msg->msg == CURLMSG_DONE) {
                r->done = 1;
                r->error = msg->data.result;
            }
        }
        if (!r->used && !r->done && curl_multi_poll(r->multi, NULL, 0, POLL_MS, &ready)) return -1;
        if (!r->used && !r->done) return PENDING;
    }
    if (!r->used) return -r->error;
    size_t n = r->used < cap ? r->used : cap;
    memcpy(out, r->bytes, n);
    r->used -= n;
    memmove(r->bytes, r->bytes + n, r->used);
    return n;
}

uint64_t or_http_status(Request *r) {
    long status = 0;
    curl_easy_getinfo(r->easy, CURLINFO_RESPONSE_CODE, &status);
    return status;
}

// Write "name:value\n" for each final response header. Return the size needed.
uint64_t or_http_headers(Request *r, char *out, size_t cap) {
    size_t used = 0;
    struct curl_header *h = NULL;
    while ((h = curl_easy_nextheader(r->easy, CURLH_HEADER, -1, h))) {
        size_t name = strlen(h->name), value = strlen(h->value), size = name + value + 2;
        if (used + size <= cap) {
            memcpy(out + used, h->name, name);
            out[used + name] = ':';
            memcpy(out + used + name + 1, h->value, value);
            out[used + size - 1] = '\n';
        }
        used += size;
    }
    return used;
}
