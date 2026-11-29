metadata description = 'Template targeted by the parameter files in this directory.'

@description('Name of the application.')
param name string

@description('Azure region.')
param location string = 'westeurope'

@description('SKU of the application.')
@allowed([
  'Basic'
  'Standard'
  'Premium'
])
param sku string = 'Standard'

@description('Number of instances.')
param instanceCount int = 1

@description('Resource tags.')
param tags object = {}

@description('Allowed CIDR ranges.')
param allowedRanges array = []

@secure()
@description('Administrator password.')
param adminPassword string

resource secret 'Microsoft.KeyVault/vaults/secrets@2025-05-01' = {
  name: '${name}-vault/admin-password'
  properties: {
    value: adminPassword
  }
}

output summary string = '${name}-${location}-${sku}-${instanceCount}-${length(tags)}-${length(allowedRanges)}'
