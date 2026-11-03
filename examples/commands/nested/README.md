# Nested commands

`alienctl fleet` groups operations that act on the fleet.

Selecting the namespace itself requires choosing one of its subcommands. Commandment renders the normal `fleet` Help and returns an unsuccessful outcome:

```sh
./alienctl fleet
```

Use `./alienctl fleet --help` when Help itself is the requested successful action.

Build the CLI from this directory:

```sh
go build -o alienctl .
```

Check fleet status:

```sh
./alienctl fleet status
```

```text
fleet status: 3 ships ready
```

Launch a ship:

```sh
./alienctl fleet launch scout-7
```

```text
launching scout-7
```
