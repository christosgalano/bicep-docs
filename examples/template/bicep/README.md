# Storage account

Deploys a storage account with an optional blob container.

## Usage

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters
    accessKey:
    name:

    // Optional parameters
    location: resourceGroup().location
    sku: 'Standard_LRS'
    tags: {
      environment: 'dev'
      owner: 'platform | ops'
    }
  }
}
```

## Resources

| Name | Type | API version |
| --- | --- | --- |
| `account` | [Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts) | 2023-05-01 |

## Parameters

| Name | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `accessKey` | string (secure) | yes | - | Shared access key that is passed to the application. |
| `location` | string | no | `resourceGroup().location` | Location of the storage account. |
| `name` | string | yes | - | Name of the storage account. |
| `sku` | string | no | `'Standard_LRS'` | Replication of the storage account. Allowed: `'Standard_LRS'`, `'Standard_GRS'`. |
| `tags` | object | no | `{"environment":"dev","owner":"platform \| ops"}` | Tags of the storage account. |

## Outputs

- `blobEndpoint` (string): Primary blob endpoint of the storage account.
- `id` (string): Resource ID of the storage account.
