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

## Modules

| Symbolic Name | Source | Condition | Description |
| --- | --- | --- | --- |
| conditional_module | ./modules/test_module/main.bicep | `deploy` | This is a conditional module. |
| plain_module | ./modules/other/main.bicep |  | This is a plain module. |

## Resources

| Symbolic Name | Type | API Version | Condition | Description |
| --- | --- | --- | --- | --- |
| conditional_resource | [Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts) | 2023-01-01 | `deploy \|\| force` | This is a conditional resource. |
| plain_resource | [Microsoft.Web/serverfarms](https://learn.microsoft.com/en-us/azure/templates/microsoft.web/serverfarms) | 2022-09-01 |  | This is a plain resource. |
