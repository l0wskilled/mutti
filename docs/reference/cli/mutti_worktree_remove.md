## mutti worktree remove

Destroy a worktree's instance with its data and remove the worktree (the branch stays)

```
mutti worktree remove <name|path> [flags]
```

### Options

```
      --force[=true|false]   also drop uncommitted changes
  -h, --help[=true|false]    help for remove
  -y, --yes[=true|false]     do not ask for confirmation
```

### Options inherited from parent commands

```
  -C, --dir string             run as if mutti was started in this directory
      --json[=true|false]      print machine-readable JSON
      --verbose[=true|false]   show what hooks print as they run, not only when one fails
```

### SEE ALSO

* [mutti worktree](mutti_worktree.md)	 - Create and remove git worktrees together with their instances

