# testdata/derived_secure/main.bicep

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| many | Optional | vmT[] (uddt) |  | (secure) |
| pick | Optional | `resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile.adminUsername` |  | (secure) |
| plain | Optional | string |  | "visible-default" |
| pwd | Optional | `resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile.adminPassword` |  | (secure) |
| typed | Optional | vmT (uddt) |  | (secure) |
| wrap | Optional | object |  | (secure) |
