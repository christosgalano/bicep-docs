metadata name = 'derived-test'
metadata description = 'Template that exercises resource-derived types.'

@description('The storage account properties.')
param accountProps resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties

@description('Optional network ACLs.')
param networkAcls resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls?

@description('The SKU name.')
param skuName resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku.name

@description('A tag value.')
param tagValue resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.tags.*

@description('IP rules.')
param ipRules resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*][]

@description('A type with resource-derived properties.')
type derivedT = {
  @description('The SKU.')
  sku: resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku
  @description('The network ACLs.')
  acls: resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls?
  @description('The IP rules.')
  rules: resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*][]
}

@description('A resource-derived type alias.')
type kindT = resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.kind

@description('A type reference.')
param derived derivedT

@description('The existing storage account.')
resource stg 'Microsoft.Storage/storageAccounts@2023-05-01' existing = {
  name: 'stg'
}

@description('The storage account properties.')
output properties resourceOutput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties = stg.properties

@description('The SKU name.')
output skuNameOut resourceOutput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku.name = stg.sku.name
