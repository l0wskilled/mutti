## mutti shell

Open a shell in a service (default: the main one), as your host user

```
mutti shell [service] [flags]
```

### Options

```
  -h, --help[=true|false]   help for shell
  -u, --user string         run as "host", "service" or user[:group]
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

