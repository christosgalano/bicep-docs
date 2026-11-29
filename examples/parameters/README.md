# Parameters Example

This example demonstrates the `parameter-files` section: bicep-docs finds the `.bicepparam` files that target a template
and documents the values they assign to its parameters.

The directory structure is as follows:

```text
bicep
├── main.bicep
├── README.md              # Generated documentation
├── env
│   ├── dev.bicepparam     # using '../main.bicep'
│   └── prod.bicepparam    # using '../main.bicep', extends '../shared/base.bicepparam'
└── shared
    └── base.bicepparam    # using none
```

- The values are the source text of the parameter files, they are not evaluated.
- `prod.bicepparam` inherits `location`, `sku` and `tags` from `shared/base.bicepparam`; they are marked with `†`.
- The value of the `@secure()` parameter `loggingKey` is never shown (nor is the value of a parameter whose type contains a secure value).

## Running the Example

1. Navigate to the `examples/parameters/bicep` directory.
2. Run the following command:

```bash
bicep-docs --input . --verbose
```

The parameter files are searched in the repository that contains the template (the nearest directory above it with a `.git` entry),
with a directory input and with a file input alike. A template that is not in a repository only gets the files in its own directory (and below).
