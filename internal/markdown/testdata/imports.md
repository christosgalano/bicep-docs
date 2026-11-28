# test.bicep

## Usage

Here is a basic example of how to use this Bicep module:

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters
    settings:

    // Optional parameters
    size: 'small'
  }
}
```

> Note: In the default values, strings enclosed in square brackets (e.g. '[resourceGroup().location]' or '[__bicep.function_name(args...)']) represent function calls or references.

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| settings | Required | settingsT (uddt) | Shared settings. |  |
| size | Optional | sizeT (uddt) | Size of the deployment. | "small" |

## User Defined Data Types (UDDTs)

| Name | Type | Description | Source | Properties |
| --- | --- | --- | --- | --- |
| localT | object | A local type. |  | [View Properties](#localt) |
| settingsT | object | Shared settings type. | `types.bicep` | [View Properties](#settingst) |
| sizeT | string | Shared size type. | `types.bicep` |  |

### localT

| Name | Type | Description |
| --- | --- | --- |
| size | sizeT (uddt) |  |
| sizes | sizeT[] (uddt) |  |

### settingsT

| Name | Type | Description |
| --- | --- | --- |
| port | int | The port. |

## User Defined Functions (UDFs)

| Name | Description | Source | Output Type |
| --- | --- | --- | --- |
| localFn | A local function. |  | string |
| prefixName | Prefixes a name. | `types.bicep` | string |

## Outputs

| Name | Type | Description |
| --- | --- | --- |
| sizeOut | sizeT (uddt) |  |
