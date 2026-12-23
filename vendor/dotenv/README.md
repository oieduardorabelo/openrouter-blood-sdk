# dotenv for Blood

Read a shell variable or fall back to a local `.env` file. Requires Blood 0.0.19 or compatible.

```blood
namespace app

pub fn main() fails { dotenv.Error } {
    provide { std.sys.Host } {
        let name = dotenv.var("NAME")? ?? "world"
        std.sys.Stdio.eprintln("Hello, $name")
    }
}
```

Add this directory as a workspace member and declare `Dep { name: "dotenv" }` in the consuming package. Allow Env and Fs access.

- `dotenv.var("NAME")?` checks the process first, including empty values. It reads `.env` from the working directory only when needed. Missing file or key returns `.None`.
- `dotenv.load("local.env")?` reads a file into a map once. Missing files raise a read error.
- `dotenv.parse(text)?` parses a string without filesystem access.

Use one assignment per line. ASCII names start with a letter or underscore and may contain digits. Optional export prefixes, comments, single and double quotes, and empty values work. Double quotes support backslash escapes for newline, carriage return, tab, quote and backslash. Last assignment wins. No interpolation, multiline strings, command execution or changes to the process environment.

Keep secrets out of Git. Run `blood check`, `blood test` and `blood lint` to verify.
