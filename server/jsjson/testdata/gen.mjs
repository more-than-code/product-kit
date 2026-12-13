// Writes node.json: what Node's JSON.parse, JSON.stringify and Number#toString give for each
// input, for jsjson's tests. Run with `node testdata/gen.mjs > testdata/node.json`.
const inputs = [
  '{"b":1,"a":2,"10":3,"2":4,"01":5,"4294967295":6,"4294967294":7,"":8,"-1":9}',
  '{"b":1,"a":2,"b":3}',
  '[]', '{}', '[[],{},[{}],{"a":[]}]', 'null', 'true', '"x"', '0', '-0',
  '{"s":"q\\"b\\\\s/\\b\\f\\n\\r\\t\\u0001\\u001f\\u007f<>&\\u2028\\u2029é😀"}',
  '["\\ud800","a\\udc00b","\\ud83d\\ude00","\\ud83d","\\ud83dx"]',
  '[1,-1,1.5,0.1,100,1e21,1e20,1.5e-7,0.000001,1e-7,123456789012,2.5e25,-0.5,1e999,-1e999,5e-324,1.7976931348623157e308,0.30000000000000004,9007199254740993,1E+2,12e-1]',
  '{"__proto__":{"x":1},"constructor":{"prototype":1}}',
  '{"nested":{"deep":[1,{"k":"v","1":true}],"e":null}}',
];
const numbers = ['0', '1', '-1', '1.5', '0.1', '100', '1e21', '1e20', '1.5e-7', '0.000001', '1e-7', '123456789012', '2.5e25', '-0.5', '5e-324', '1.7976931348623157e308', '0.30000000000000004', '123e-20', '1e-6'];
const cases = inputs.map((input) => {
  const v = JSON.parse(input);
  return { input, compact: JSON.stringify(v), indent2: JSON.stringify(v, null, 2), indentTab: JSON.stringify(v, null, '\t') };
});
const nums = numbers.map((n) => ({ in: n, out: String(Number(n)) }));
process.stdout.write(JSON.stringify({ node: process.version, cases, numbers: nums }, null, 2) + '\n');
