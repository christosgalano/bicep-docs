# Usage fixture

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| pAdd | Optional | string |  | "[string(add(length(parameters('pQuote')), 1))]" |
| pAnd | Optional | string |  | "[string(and(not(empty(parameters('pQuote'))), true()))]" |
| pArray | Optional | array |  | ["[parameters('pQuote')]", "x"] |
| pBig | Optional | int |  | 5000000000 |
| pBracket | Optional | string |  | "[x" |
| pBracketEscaped | Optional | string |  | "[[x" |
| pBracketPair | Optional | string |  | "[[[x]" |
| pCaseEq | Optional | bool |  | "[equals(toLower(parameters('pQuote')), toLower('x'))]" |
| pCaseNeq | Optional | bool |  | "[not(equals(toLower(parameters('pQuote')), toLower('x')))]" |
| pCoalesce | Optional | string |  | "[coalesce(parameters('pQuote'), 'x')]" |
| pCoalesceChain | Optional | string |  | "[coalesce(coalesce(parameters('pOpt'), parameters('pQuote')), 'x')]" |
| pCoalesceTernary | Optional | string |  | "[if(equals(coalesce(parameters('pOpt'), parameters('pQuote')), 'x'), 'a', 'b')]" |
| pCompare | Optional | bool |  | "[or(or(or(lessOrEquals(parameters('pNum'), 1), greaterOrEquals(parameters('pNum'), 5)), less(parameters('pNum'), 0)), greater(parameters('pNum'), 9))]" |
| pConcat | Optional | string |  | "[concat('a', 'b')]" |
| pDeployment | Optional | string |  | "[deployment().name]" |
| pEq | Optional | bool |  | "[equals(parameters('pQuote'), 'x')]" |
| pEquals | Optional | string |  | "[string(equals(parameters('pQuote'), 'x'))]" |
| pFlag | Optional | bool |  | true |
| pFmtBackslash | Optional | string |  | "[format('{0}a\\b', parameters('pQuote'))]" |
| pFmtDollar | Optional | string |  | "[format('{0}${{x}}', parameters('pQuote'))]" |
| pFmtNewline | Optional | string |  | "[format('{0}a\nb', parameters('pQuote'))]" |
| pFmtQuote | Optional | string |  | "[format('{0}it''s', parameters('pQuote'))]" |
| pFormat | Optional | string |  | "[format('{0}-x', parameters('pQuote'))]" |
| pFromEnd | Optional | string |  | "[indexFromEnd(parameters('pSrcArr'), 1)]" |
| pGrouped | Optional | bool |  | "[and(or(parameters('pFlag'), parameters('pFlag')), parameters('pFlag'))]" |
| pGroupedMath | Optional | int |  | "[mul(add(parameters('pNum'), 1), 3)]" |
| pInt | Optional | int |  | "[int('5')]" |
| pInterpBraces | Optional | string |  | "[format('{{{0}}}', parameters('pQuote'))]" |
| pInterpDollar | Optional | string |  | "[format('${0}', parameters('pQuote'))]" |
| pInterpDollarBrace | Optional | string |  | "[format('${{{0}}}', parameters('pQuote'))]" |
| pInterpEscapes | Optional | string |  | "[format('it''s {0} a\\b\n{{x}}', parameters('pQuote'))]" |
| pInterpMixed | Optional | string |  | "[format('a{0}b{1}c{2}', parameters('pQuote'), add(parameters('pNum'), 1), if(parameters('pFlag'), 'y', 'n'))]" |
| pItems | Optional | array |  | "[items(parameters('pSrcObj'))]" |
| pJson | Optional | object |  | "[json('{\"a\": 1}')]" |
| pLambdaFilter | Optional | array |  | "[filter(parameters('pSrcArr'), lambda('x', true()))]" |
| pLambdaMap | Optional | array |  | "[map(parameters('pSrcArr'), lambda('x', 'c'))]" |
| pLambdaMap2 | Optional | array |  | "[map(parameters('pSrcArr'), lambda('x', 'i', parameters('pQuote')))]" |
| pLambdaReduce | Optional | int |  | "[reduce(parameters('pSrcArr'), 0, lambda('cur', 'next', 1))]" |
| pLambdaSort | Optional | array |  | "[sort(parameters('pSrcArr'), lambda('a', 'b', true()))]" |
| pLocation | Optional | string |  | "[resourceGroup().location]" |
| pMixedMath | Optional | int |  | "[sub(add(parameters('pNum'), mul(1, 3)), mod(div(parameters('pNum'), 2), 2))]" |
| pNegOperand | Optional | int |  | "[sub(parameters('pNum'), -1)]" |
| pNegated | Optional | int |  | "[sub(0, parameters('pNum'))]" |
| pNegative | Optional | int |  | -5000000000 |
| pNeq | Optional | bool |  | "[not(equals(parameters('pQuote'), 'x'))]" |
| pNestedArray | Optional | array |  | ["[parameters('pQuote')]", "[add(parameters('pNum'), 1)]", ["[parameters('pQuote')]"], {"k": "[parameters('pQuote')]"}] |
| pNestedObject | Optional | object |  | {"a": "[parameters('pQuote')]", "b-c": "[add(parameters('pNum'), 1)]", "nested": {"items": ["[parameters('pQuote')]", "[mul(parameters('pNum'), 2)]"]}, "tern": "[if(parameters('pFlag'), 1, 2)]"} |
| pNonNull | Optional | string |  | "[parameters('pOpt')]" |
| pNot | Optional | string |  | "[string(not(empty(parameters('pQuote'))))]" |
| pNotAnd | Optional | bool |  | "[not(and(parameters('pFlag'), parameters('pFlag')))]" |
| pNum | Optional | int |  | 2 |
| pObject | Optional | object |  | {"a": "[parameters('pQuote')]", "b-c": "y", "false": 2,"if": 4,"null": 3,"true": 1} |
| pOpt | Optional | string |  | null |
| pOrAnd | Optional | bool |  | "[or(parameters('pFlag'), and(greater(parameters('pNum'), 1), parameters('pFlag')))]" |
| pQuote | Optional | string |  | "it's" |
| pSafe | Optional | string |  | "[coalesce(tryGet(parameters('pSrcObj'), 'a'), 'd')]" |
| pSafeChain | Optional | string |  | "[coalesce(tryGet(parameters('pSrcObj'), 'a', 'b'), 'd')]" |
| pSafeDash | Optional | string |  | "[coalesce(tryGet(parameters('pSrcObj'), 'a-b'), 'd')]" |
| pSafeIndex | Optional | string |  | "[coalesce(tryGet(parameters('pSrcArr'), 0), 'd')]" |
| pSpreadArray | Optional | array |  | "[flatten(createArray(parameters('pSrcArr'), createArray(1)))]" |
| pSpreadObject | Optional | object |  | "[shallowMerge(createArray(parameters('pSrcObj'), createObject('a', 1)))]" |
| pSrcArr | Optional | array |  | [] |
| pSrcObj | Optional | object |  | {} |
| pStamp | Optional | string | Default only valid in a parameter default; commented out in Usage. | "[utcNow('u')]" |
| pString | Optional | string |  | "[string(parameters('pNum'))]" |
| pSubSub | Optional | int |  | "[sub(parameters('pNum'), sub(parameters('pNum'), 1))]" |
| pSubstring | Optional | string |  | "[substring(parameters('pQuote'), 0, sub(parameters('pNum'), 1))]" |
| pTernary | Optional | string |  | "[if(empty(parameters('pQuote')), 'a', 'b')]" |
| pTernaryCond | Optional | string |  | "[if(if(parameters('pFlag'), true(), false()), 'x', 'y')]" |
| pTernaryNested | Optional | int |  | "[if(parameters('pFlag'), if(greater(parameters('pNum'), 1), 1, 2), 3)]" |
| pTernaryNum | Optional | int |  | "[if(parameters('pFlag'), 3, 1)]" |
| pToLower | Optional | string |  | "[toLower(parameters('pQuote'))]" |
| pUnique | Optional | string |  | "[uniqueString(resourceGroup().id)]" |
| rCount | Required | int |  |  |
| rName | Required | string |  |  |
