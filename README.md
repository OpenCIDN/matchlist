# matchlist

A lock-free Go library to match, format and prune allowlist and blocklist files.

```
# Comment
docker.io/library/nginx # exact
docker.io/library/*     # one level
registry.k8s.io/**      # all levels
```

A `*` or `**` must end its path segment, so `a-*` is valid and `*-a` is not.
A host matches only itself, not its subdomains, and can't have a `*`.

```go
list, err := matchlist.Parse(data) // load once, reports invalid rules by line
list.Match("docker.io/library/nginx")

list.Format()         // sort between comment lines, comments are kept
list.Prune().Format() // also remove rules that another rule covers
list.Redundant()      // list those rules, and what covers them
```

Or from the command line, with `-w` to write files, `-l` to list unformatted ones and `-prune` to prune:

```
go run github.com/OpenCIDN/matchlist/cmd/format@latest -w allows.txt
```
