using 'main.bicep'
param pwd = 'VAL-direct'
param wrap = {
  os: {
    adminPassword: 'VAL-wrapped'
  }
}
param typed = {
  os: {
    adminPassword: 'VAL-typed'
  }
}
param many = [
  {
    os: {
      adminPassword: 'VAL-many'
    }
  }
]
param pick = 'DEF-allowed2'
param plain = 'visible-value'
