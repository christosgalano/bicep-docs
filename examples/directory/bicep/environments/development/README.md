# development

## Description

Deploy to the development environment.

## Usage

Here is a basic example of how to use this Bicep module:

```bicep
module reference_name 'path_to_module | container_registry_reference' = {
  name: 'deployment_name'
  params: {
    // Required parameters

    // Optional parameters
    location: 'westeurope'
    rgName: 'rgtest123'
  }
}
```

## Modules

| Symbolic Name | Source | Description |
| --- | --- | --- |
| identity | ../../modules/identity/main.bicep | Create a User Assigned Identity. |

## Resources

| Symbolic Name | Type | API Version | Description |
| --- | --- | --- | --- |
| rg | [Microsoft.Resources/resourceGroups](https://learn.microsoft.com/en-us/azure/templates/microsoft.resources/resourcegroups) | 2023-07-01 | Resource Group to deploy the resources. |

## Dependencies

Arrows point from a resource or module to the ones that depend on it. Modules have a double border and existing resources a dashed one.

```mermaid
flowchart LR
  n_identity[["identity<br/>../../modules/identity/main.bicep"]]
  n_rg["rg<br/>Microsoft.Resources/resourceGroups"]
  n_rg --> n_identity
```

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| location | Optional | string | Location to deploy the resources. | "westeurope" |
| rgName | Optional | string | Name of the resource group to deploy the resources. | "rgtest123" |

## Outputs

| Name | Type | Description |
| --- | --- | --- |
| identityClientId | string | Client ID of the User Assigned Identity. |
