# Keyed values

`alienctl` accepts one application-defined flag occurrence and decomposes it into ordinary keyed contributions.

Build the CLI from this directory:

```sh
go build -o alienctl .
```

Supply two labels in one occurrence:

```sh
./alienctl --labels=app=web,tier=frontend
```

```text
app=web
tier=frontend
```

`KeyedEntries` owns only the occurrence syntax. The existing `Value.Keyed` language still owns what keys and values mean, and ordinary keyed resolution still owns duplicate and precedence behavior.
