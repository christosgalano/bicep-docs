metadata name = 'Web application'
metadata description = 'Deploys the storage account of a web application; the .bicepparam files in env/ provide its parameters.'

@description('Name of the application, used as the prefix of the storage account.')
@minLength(3)
@maxLength(11)
param appName string

@description('Azure region of the resources.')
param location string = resourceGroup().location

@description('SKU of the storage account.')
@allowed([
  'Standard_LRS'
  'Standard_GRS'
])
param sku string = 'Standard_LRS'

@description('Tags applied to the resources.')
param tags object = {}

@secure()
@description('Access key of the external logging service.')
param loggingKey string

resource storage 'Microsoft.Storage/storageAccounts@2023-05-01' = {
  name: '${appName}${uniqueString(resourceGroup().id)}'
  location: location
  tags: tags
  sku: {
    name: sku
  }
  kind: 'StorageV2'
  properties: {
    minimumTlsVersion: 'TLS1_2'
  }
}

output storageName string = storage.name
