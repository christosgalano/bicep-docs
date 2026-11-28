metadata name = 'extensions-test'
metadata description = 'Template that exercises Bicep extensions (Microsoft Graph).'

extension 'br:mcr.microsoft.com/bicep/extensions/microsoftgraph/v1.0:1.0.0' as graph

@description('Display name of the group.')
param groupName string

@description('The Microsoft Graph group.')
resource group 'Microsoft.Graph/groups@v1.0' = {
  displayName: groupName
  mailEnabled: false
  mailNickname: groupName
  securityEnabled: true
  uniqueName: groupName
}

@description('A federated identity credential of the group.')
resource credential 'Microsoft.Graph/applications/federatedIdentityCredentials@v1.0' existing = {
  name: 'applications/credential'
}

@description('A storage account (ARM resource).')
resource st 'Microsoft.Storage/storageAccounts@2023-01-01' existing = {
  name: 'st'
}
