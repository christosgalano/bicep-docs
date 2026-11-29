using '../main.bicep'

param name = 'app-dev'
param instanceCount = 1

/* Secrets come from the environment. */
param adminPassword = readEnvironmentVariable('ADMIN_PASSWORD', 'dev-only-password')

param allowedRanges = [
  '10.0.0.0/24'
  '10.0.1.0/24'
]
