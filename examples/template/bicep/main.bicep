metadata name = 'Storage account'
metadata description = 'Deploys a storage account with an optional blob container.'

@description('Name of the storage account.')
@minLength(3)
@maxLength(24)
param name string

@description('Location of the storage account.')
param location string = resourceGroup().location

@description('Replication of the storage account.')
@allowed([
  'Standard_LRS'
  'Standard_GRS'
])
param sku string = 'Standard_LRS'

@description('Shared access key that is passed to the application.')
@secure()
param accessKey string

@description('Tags of the storage account.')
param tags object = {
  environment: 'dev'
  owner: 'platform | ops'
}

@description('The storage account.')
resource account 'Microsoft.Storage/storageAccounts@2023-05-01' = {
  name: name
  location: location
  tags: tags
  sku: {
    name: sku
  }
  kind: 'StorageV2'
}

@description('Resource ID of the storage account.')
output id string = account.id

@description('Primary blob endpoint of the storage account.')
output blobEndpoint string = account.properties.primaryEndpoints.blob
