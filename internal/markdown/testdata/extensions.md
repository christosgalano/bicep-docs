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

## Resources

| Symbolic Name | Type | API Version | Description |
| --- | --- | --- | --- |
| graph_credential | [Microsoft.Graph/applications/federatedIdentityCredentials](https://learn.microsoft.com/graph/templates/bicep/reference/federatedidentitycredentials?view=graph-bicep-1.0) | v1.0 | This is a Graph child resource. |
| graph_group | [Microsoft.Graph/groups](https://learn.microsoft.com/graph/templates/bicep/reference/groups?view=graph-bicep-1.0) | v1.0 | This is a Graph resource. |
| st | [Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts) | 2023-05-01 | This is an ARM resource. |

## Extensions

| Alias | Provider | Version |
| --- | --- | --- |
| graph | MicrosoftGraph | 1.0.0 |
| kubernetes | Kubernetes | 1.0.0 |
