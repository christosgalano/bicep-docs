# test.bicep

## Usage

Here is a basic example of how to use this Bicep module:

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters
    accountProps:
    ipRules:
    tagValue:

    // Optional parameters
    networkAcls: null
  }
}
```

> Note: In the default values, strings enclosed in square brackets (e.g. '[resourceGroup().location]' or '[__bicep.function_name(args...)']) represent function calls or references.

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| accountProps | Required | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties` | The storage account properties. |  |
| ipRules | Required | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*][]` | IP rules. |  |
| networkAcls | Optional | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls` | Optional network ACLs. | null |
| tagValue | Required | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.tags.*` | A tag value. |  |

## User Defined Data Types (UDDTs)

| Name | Type | Description | Properties |
| --- | --- | --- | --- |
| derivedT | object | A type with resource-derived properties. | [View Properties](#derivedt) |
| kindT | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.kind` | A resource-derived type alias. |  |

### derivedT

| Name | Type | Description |
| --- | --- | --- |
| sku | `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku` | The SKU. |

## Outputs

| Name | Type | Description |
| --- | --- | --- |
| properties | `resourceOutput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties` | The storage account properties. |
