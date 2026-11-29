# Web application

## Description

Deploys the storage account of a web application; the .bicepparam files in env/ provide its parameters.

## Usage

Here is a basic example of how to use this Bicep module:

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters
    appName:
    loggingKey:

    // Optional parameters
    location: resourceGroup().location
    sku: 'Standard_LRS'
    tags: {}
  }
}
```

## Resources

| Symbolic Name | Type | API Version | Description |
| --- | --- | --- | --- |
| storage | [Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts) | 2023-05-01 |  |

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| appName | Required | string | Name of the application, used as the prefix of the storage account. |  |
| location | Optional | string | Azure region of the resources. | "[resourceGroup().location]" |
| loggingKey | Required | string (secure) | Access key of the external logging service. |  |
| sku | Optional | string | SKU of the storage account. | "Standard_LRS" |
| tags | Optional | object | Tags applied to the resources. | {} |

## Parameter Files

Values are the source text of the `.bicepparam` files that use this template; they are not evaluated. `-` means that a file does not set the parameter, and the values of secure parameters are hidden.

| Parameter | `env/dev.bicepparam` | `env/prod.bicepparam` |
| --- | --- | --- |
| appName | `'webapp-dev'` | `'webapp-prod'` |
| location | - | `'westeurope'`† |
| loggingKey | (secure) | (secure) |
| sku | `'Standard_LRS'` | `'Standard_GRS'`† |
| tags | - | `{ owner: 'platform-team' }`† |

† Inherited from `shared/base.bicepparam`

## Outputs

| Name | Type | Description |
| --- | --- | --- |
| storageName | string |  |
