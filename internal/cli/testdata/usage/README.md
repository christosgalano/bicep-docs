# Usage fixture

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| pAdd | Optional | string |  | "[string(add(length(parameters('pQuote')), 1))]" |
| pAnd | Optional | string |  | "[string(and(not(empty(parameters('pQuote'))), true()))]" |
| pArray | Optional | array |  | ["[parameters('pQuote')]", "x"] |
| pBracket | Optional | string |  | "[x" |
| pBracketEscaped | Optional | string |  | "[[x" |
| pBracketPair | Optional | string |  | "[[[x]" |
| pCoalesce | Optional | string |  | "[coalesce(parameters('pQuote'), 'x')]" |
| pConcat | Optional | string |  | "[concat('a', 'b')]" |
| pEquals | Optional | string |  | "[string(equals(parameters('pQuote'), 'x'))]" |
| pFmtBackslash | Optional | string |  | "[format('{0}a\\b', parameters('pQuote'))]" |
| pFmtDollar | Optional | string |  | "[format('{0}${{x}}', parameters('pQuote'))]" |
| pFmtNewline | Optional | string |  | "[format('{0}a\nb', parameters('pQuote'))]" |
| pFmtQuote | Optional | string |  | "[format('{0}it''s', parameters('pQuote'))]" |
| pFormat | Optional | string |  | "[format('{0}-x', parameters('pQuote'))]" |
| pLocation | Optional | string |  | "[resourceGroup().location]" |
| pNot | Optional | string |  | "[string(not(empty(parameters('pQuote'))))]" |
| pObject | Optional | object |  | {"a": "[parameters('pQuote')]", "b-c": "y", "false": 2,"if": 4,"null": 3,"true": 1} |
| pQuote | Optional | string |  | "it's" |
| pTernary | Optional | string |  | "[if(empty(parameters('pQuote')), 'a', 'b')]" |
| pUnique | Optional | string |  | "[uniqueString(resourceGroup().id)]" |
| rCount | Required | int |  |  |
| rName | Required | string |  |  |
