## mutti env

Print the MUTTI_* variables, for `mutti env | source` (fish) or `eval "$(mutti env)"`

```
mutti env [flags]
```

### Options

```
      --format string       sh or fish (default: from $SHELL)
  -h, --help[=true|false]   help for env
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

