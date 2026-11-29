param pwd resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile.adminPassword = 'DEF-direct'
param wrap {
  os: resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile
} = {
  os: {
    adminPassword: 'DEF-wrapped'
  }
}

type vmT = {
  os: resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile
}
param typed vmT = {
  os: {
    adminPassword: 'DEF-typed'
  }
}
param many vmT[] = [
  {
    os: {
      adminPassword: 'DEF-many'
    }
  }
]

@allowed([
  'DEF-allowed1'
  'DEF-allowed2'
])
param pick resourceInput<'Microsoft.Compute/virtualMachines@2024-07-01'>.properties.osProfile.adminUsername = 'DEF-allowed1'

param plain string = 'visible-default'

output echo string = '${pwd}${wrap.os.?adminPassword}${typed.os.?adminPassword}${many[0].os.?adminPassword}${pick}${plain}'
