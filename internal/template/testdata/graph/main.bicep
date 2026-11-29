metadata description = 'Fixture for the deployment graph: loops, conditions, existing and child resources, modules.'

param location string = resourceGroup().location
param deployInsights bool = true
param names array = [
  'a'
  'b'
]

// A resource loop.
resource accounts 'Microsoft.Storage/storageAccounts@2023-05-01' = [
  for name in names: {
    name: 'st${name}${uniqueString(resourceGroup().id)}'
    location: location
    sku: {
      name: 'Standard_LRS'
    }
    kind: 'StorageV2'
  }
]

// A conditional resource.
resource insights 'Microsoft.Insights/components@2020-02-02' = if (deployInsights) {
  name: 'ai-fixture'
  location: location
  kind: 'web'
  properties: {
    Application_Type: 'web'
  }
}

// An existing resource that other resources depend on.
resource vnet 'Microsoft.Network/virtualNetworks@2024-05-01' existing = {
  name: 'vnet-shared'
}

// A child resource declared with the parent property, and one nested inside its parent.
resource subnet 'Microsoft.Network/virtualNetworks/subnets@2024-05-01' = {
  parent: vnet
  name: 'snet-workload'
  properties: {
    addressPrefix: '10.0.1.0/24'
  }
}

resource data 'Microsoft.Storage/storageAccounts@2023-05-01' = {
  name: 'stdata${uniqueString(resourceGroup().id)}'
  location: location
  sku: {
    name: 'Standard_LRS'
  }
  kind: 'StorageV2'

  resource blob 'blobServices' = {
    name: 'default'
  }
}

// A child resource whose parent is a nested child.
resource container 'Microsoft.Storage/storageAccounts/blobServices/containers@2023-05-01' = {
  parent: data::blob
  name: 'logs'
}

// A module in a loop, depending on the existing subnet.
module storages 'modules/storage.bicep' = [
  for name in names: {
    name: 'storage-${name}'
    params: {
      name: 'stm${name}${uniqueString(resourceGroup().id)}'
      location: subnet.properties.addressPrefix == '' ? location : location
    }
  }
]

// A module that depends on a resource.
module single 'modules/storage.bicep' = {
  name: 'storage-single'
  params: {
    name: 'sts${uniqueString(resourceGroup().id)}'
    location: insights.location
  }
}

output blobName string = data::blob.name
