# test.bicep

## Usage

Here is a basic example of how to use this Bicep module:

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters

    // Optional parameters
  }
}
```

> Note: In the default values, strings enclosed in square brackets (e.g. '[resourceGroup().location]' or '[__bicep.function_name(args...)']) represent function calls or references.

## Modules

| Symbolic Name | Source | Batch Size | Description |
| --- | --- | --- | --- |
| batch_module | ./modules/batch/main.bicep | 2 | This is a module loop with a batch size. |
| plain_module | ./modules/plain/main.bicep |  | This is a plain module. |

## Resources

| Symbolic Name | Type | API Version | Batch Size | Description |
| --- | --- | --- | --- | --- |
| batch_resource | [Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts) | 2023-05-01 | 1 | This is a resource loop with a batch size. |
| graph_group | [Microsoft.Graph/groups](https://learn.microsoft.com/en-us/azure/templates/microsoft.graph/groups) | v1.0 |  | This is an extension resource. |
