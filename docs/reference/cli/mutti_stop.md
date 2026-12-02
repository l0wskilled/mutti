## mutti stop

Stop the instance's containers, or some services', and keep everything

```
mutti stop [service...] [flags]
```

### Options

```
  -h, --help[=true|false]   help for stop
      --overlay strings     enable an x-mutti overlay (repeatable)
      --profile strings     enable a Compose profile (repeatable)
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

