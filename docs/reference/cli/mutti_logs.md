## mutti logs

Show the instance's logs (flags as for docker compose logs)

```
mutti logs [--overlay <name>] [docker compose logs flags] [service...] [flags]
```

### Options

```
  -h, --help[=true|false]   help for logs
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

