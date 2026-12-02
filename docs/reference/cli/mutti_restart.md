## mutti restart

Restart the instance's running services, or the given ones, and wait until they are healthy

```
mutti restart [service...] [flags]
```

### Options

```
  -h, --help[=true|false]   help for restart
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

