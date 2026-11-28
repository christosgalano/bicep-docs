metadata name = 'batchsize-test'
metadata description = 'Template that exercises the @batchSize decorator.'

@sys.batchSize(2)
@sys.description('This is a module loop with a batch size.')
module batch_module './modules/test_module/main.bicep' = [for i in range(0, 3): {
  name: 'test${i}'
}]

@sys.description('This is a module loop without a batch size.')
module plain_module './modules/test_module/main.bicep' = [for i in range(0, 3): {
  name: 'plain${i}'
}]

@batchSize(1)
@sys.description('This is a resource loop with a batch size.')
resource batch_resource 'Microsoft.Storage/storageAccounts@2023-01-01' = [for i in range(0, 3): {
  name: 'batch${i}'
  location: 'westus'
  sku: {
    name: 'Standard_LRS'
  }
  kind: 'StorageV2'
}]

@sys.description('This is a plain resource.')
resource plain_resource 'Microsoft.Storage/storageAccounts@2023-01-01' = {
  name: 'plain'
  location: 'westus'
  sku: {
    name: 'Standard_LRS'
  }
  kind: 'StorageV2'
}
