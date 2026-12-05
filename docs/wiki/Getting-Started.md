## 1. Install Go 1.24+

**macOS (Apple Silicon)**

```bash
brew install go
```

**Linux (amd64 or arm64)**

```bash
GO_VERSION=1.24.7
ARCH=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
curl -fsSLO "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz"
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "go${GO_VERSION}.linux-${ARCH}.tar.gz"
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile && source ~/.profile
```

## 2. Clone the repos as siblings

draft builds against local checkouts of weft, shuttle and sley (the matching kernel "did you mean" uses) until those are published (`go.mod` replaces them with `../weft`, `../shuttle` and `../sley`):

```bash
mkdir -p ~/src/heedle-ai && cd ~/src/heedle-ai
git clone https://github.com/heedle-ai/weft.git
git clone https://github.com/heedle-ai/shuttle.git
git clone https://github.com/heedle-ai/sley.git
git clone https://github.com/heedle-ai/draft.git
cd draft
go test -race ./...
```

No Temporal server is needed for the tests. They run compiled plans through shuttle's real workflow in Temporal's in-process test suite.

## 3. Compile a program

```go
src := draft.Source(`(pipe (par (echo "a") (echo "b")) echo)`)

p, err := draft.Compile(context.Background(), draft.DefaultRegistry(), src)
if err != nil {
	fmt.Println(err)
	return
}
for _, n := range p.Nodes {
	fmt.Println(n.ID, n.Activity, n.Args, n.Requires)
}
```

```text
n0 Echo [a] []
n1 Echo [b] []
n2 Echo [] [n0 n1]
```

This is `ExampleCompile` in `example_test.go`, so `go test` checks it.

## 4. Run it on Temporal

A compiled plan is an ordinary `plan.Plan`. Start a worker that registers shuttle's workflow (`plan.Register(w)`), then submit:

```go
run, err := draft.Submit(ctx, c, p, client.StartWorkflowOptions{TaskQueue: "shuttle-echo"})

var res plan.Result
err = run.Get(ctx, &res) // res.Outputs["n2"] == "a b"
```

For a complete runnable worker and submitter, see [shuttle's Getting Started](https://github.com/heedle-ai/shuttle/wiki/Getting-Started). Swap its `demoPlan()` for `p`.

`n2` receives `"a b"` because `echo` with no arguments joins its upstream outputs in node-ID order. `TestPar_FanOutThenFanIn` in `run_test.go` checks this.

## Errors you'll see

Compile fails before anything runs:

| Program | Error |
|---|---|
| `(pipe (echo "a") shout)` | `block 0: stage 1: unknown builtin "shout" (known: echo)` |
| `(pipe (echo "a") ecoh)` | `block 0: stage 1: unknown builtin "ecoh": did you mean echo? (known: echo)` |
| `(echo "a" "b")` | `block 0: stage 0: builtin "echo": got 2 args, want 0-1` |
| `(echo 42)` | `block 0: stage 0: builtin "echo": arg 0 is number, want string` |
| `(pipe (echo "a"` | `draft.Parse: sexpr: 1:16: unclosed '(' at end of input` |
| `(echo "a\q")` | `draft.Parse: sexpr: 1:7: unterminated string, or an escape other than \n \t \r \" \\` |

### Did you mean

A name that isn't known is answered with the closest ones that are. This holds for a command, a `block` option (`:bakend`), a backend and a mode:

```go
_, err := draft.Compile(context.Background(), draft.DefaultRegistry(), draft.Source(`(pipe (echo "a") ecoh)`))
fmt.Println(err)
// Output: block 0: stage 1: unknown builtin "ecoh": did you mean echo? (known: echo)
```

`ExampleCompile_didYouMean` runs this. Closeness is [sley](https://github.com/heedle-ai/sley)'s `Distance`: the fewest insertions, deletions, substitutions and swaps of two neighbouring characters. A name is suggested when it is within two edits (`SuggestWithin`), and never more than a third of the length of the name written, so within one edit for a name under six characters: `get` isn't `act`. An error names at most three (`MaxSuggestions`), closest first, equally close ones in byte order, so the same program always gets the same message. The suggestion is added to the error; its type and the rest of its words stay as they were, and a name close to nothing gets the message it always got (`TestInv_UnknownNamesSayDidYouMean`). For a command, `UnknownBuiltinError.Suggestions()` gives the names; they are always commands the registry has and a program can call (`TestInv_SuggestionsAreKnownNames`).

A command's own options (the keywords among its arguments, such as act's `:uses`) are the command's to check, when its step runs: draft passes them on as strings and suggests nothing for them.

Next: [Language](Language).
