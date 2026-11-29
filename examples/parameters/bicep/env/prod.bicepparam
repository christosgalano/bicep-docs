using '../main.bicep'
extends '../shared/base.bicepparam'

param appName = 'webapp-prod'
param loggingKey = az.getSecret('00000000-0000-0000-0000-000000000000', 'rg-prod', 'kv-prod', 'logging-key')
