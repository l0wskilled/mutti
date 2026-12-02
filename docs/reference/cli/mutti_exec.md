## mutti exec

Run a command in a service of this instance, as your host user

```
mutti exec <service> -- <command> [args...] [flags]
```

### Options

```
  -e, --env stringArray     set an environment variable, KEY=VALUE (repeatable)
  -h, --help[=true|false]   help for exec
  -u, --user string         run as "host", "service" or user[:group] (default from x-mutti exec.user)
  -w, --workdir string      working directory inside the container
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti](mutti.md)	 - Parallel, isolated Docker Compose environments per worktree

