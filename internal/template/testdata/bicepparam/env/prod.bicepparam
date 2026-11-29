using '../main.bicep'
extends '../shared/base.bicepparam'

param name = 'app-prod'
param sku = 'Premium'
param instanceCount = readEnvironmentVariable('INSTANCE_COUNT', '3') == '3' ? 3 : 5
param adminPassword = az.getSecret('00000000-0000-0000-0000-000000000000', 'rg-prod', 'kv-prod', 'admin-password')
param tags = {
  owner: 'platform-team'
  environment: 'prod'
}
