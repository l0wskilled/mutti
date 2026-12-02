## mutti reset

Delete the instance's data and start it fresh (bootstrap runs again)

```
mutti reset [flags]
```

### Options

```
      --build[=true|false]   rebuild images before starting
  -h, --help[=true|false]    help for reset
      --overlay strings      enable an x-mutti overlay (repeatable)
      --profile strings      enable a Compose profile (repeatable)
  -y, --yes[=true|false]     do not ask for confirmation
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

