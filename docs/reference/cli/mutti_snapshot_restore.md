## mutti snapshot restore

Replace the instance's data with a snapshot and start it again

```
mutti snapshot restore <name> [flags]
```

### Options

```
  -h, --help              help for restore
      --overlay strings   enable an x-mutti overlay (repeatable)
      --profile strings   enable a Compose profile (repeatable)
  -y, --yes               do not ask for confirmation
```

### Options inherited from parent commands

```
  -C, --dir string   run as if mutti was started in this directory
      --json         print machine-readable JSON
```

### SEE ALSO

* [mutti snapshot](mutti_snapshot.md)	 - Save the instance's data and go back to it later

