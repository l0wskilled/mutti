## mutti tidy

Remove instances whose worktree is gone, stop idle ones (shows them only, unless --yes)

```
mutti tidy [flags]
```

### Options

```
  -h, --help[=true|false]   help for tidy
      --idle duration       also stop running instances unused for this long, e.g. 24h
      --project string      only this project's instances
  -y, --yes[=true|false]    do it
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

