metadata name = 'existing-test'
metadata description = 'Template that exercises existing resources and @nullIfNotFound.'

@sys.description('Whether to look up the optional resources.')
param deploy bool = true

@sys.description('This is a plain existing resource.')
resource existing_plain 'Microsoft.Storage/storageAccounts@2023-01-01' existing = {
  name: 'existingplain'
}

@sys.description('This is a conditional existing resource.')
resource existing_conditional 'Microsoft.Storage/storageAccounts@2023-01-01' existing = if (deploy) {
  name: 'existingconditional'
}

@sys.description('This is an existing resource with a loop.')
resource existing_loop 'Microsoft.Storage/storageAccounts@2023-01-01' existing = [for i in range(0, 2): {
  name: 'existingloop${i}'
}]

@nullIfNotFound()
@sys.description('This is an existing resource that is null if not found.')
resource null_if_not_found 'Microsoft.Storage/storageAccounts@2023-01-01'   existing   =   {
  name: 'nullifnotfound'
}

@sys.description('This is a new resource.')
resource new_resource 'Microsoft.Storage/storageAccounts@2023-01-01' = {
  name: 'newresource'
  location: 'westus'
  sku: {
    name: 'Standard_LRS'
  }
  kind: 'StorageV2'
}
