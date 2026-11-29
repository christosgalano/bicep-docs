using '../main.bicep'

param appName = 'webapp-dev'
param sku = 'Standard_LRS'
param loggingKey = readEnvironmentVariable('LOGGING_KEY', 'dev-only-key')
