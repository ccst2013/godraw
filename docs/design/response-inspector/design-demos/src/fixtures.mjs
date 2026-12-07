// Offline fixture only. No example URL is fetched.
const method = 'POST';
const draftURL = 'https://{{baseUrl}}/v1/orders/search?region={{region}}';
const resolvedURL = 'https://api.example.test/v1/orders/search?region=cn-east-1&include=items%2Cshipment';
const requestBody = '{"customerId":"cus_1092","status":["paid","shipped"],"limit":20}';
const requestHeaders = {
  Accept: 'application/json',
  'Content-Type': 'application/json; charset=utf-8',
  'X-Client': 'godraw-design-fixture',
  'X-Request-Id': 'req_demo_a78fdc29',
};
const outgoing = { method, url: resolvedURL, headers: requestHeaders, body: requestBody };
const json = '{"data":{"orderId":"ord_20261204_0715","status":"paid","total":269.90,"currency":"CNY","items":[{"sku":"KB-75","name":"机械键盘","quantity":1,"unitPrice":229.90},{"sku":"CB-02","name":"编织数据线","quantity":2,"unitPrice":20.00}],"shipment":{"method":"standard","trackingNumber":null}},"meta":{"requestId":"req_demo_a78fdc29","sequence":9007199254740993,"hasMore":false}}';
const headers = {
  'Cache-Control': 'private, max-age=60',
  'Content-Type': 'application/json; charset=utf-8',
  Date: 'Fri, 04 Dec 2026 02:15:00 GMT',
  Link: '<https://api.example.test/v1/orders/search?region=cn-east-1&include=items%2Cshipment&cursor=eyJvcmRlcklkIjoib3JkXzIwMjYxMjA0XzA3MTUiLCJkaXJlY3Rpb24iOiJuZXh0In0>; rel="next"',
  Vary: 'Accept-Encoding',
  'X-Request-Id': 'req_demo_a78fdc29',
};
const examples = {
  json: { label: '200 · JSON', code: 200, reason: 'OK', duration: 128, headers, body: json, outgoing },
  text: { label: '200 · Text', code: 200, reason: 'OK', duration: 32, headers: { 'Content-Type': 'text/plain; charset=utf-8' }, body: '订单服务诊断页\nready: true\n<note>这里是文本，不是 HTML。</note>\n', outgoing },
  invalid: { label: '200 · 无效 JSON', code: 200, reason: 'OK', duration: 38, headers: { 'Content-Type': 'application/json' }, body: '{"data": [\n  "ord_20261204_0715",\n', outgoing },
  empty: { label: '204 · 空 Body', code: 204, reason: 'No Content', duration: 40, headers: { 'X-Request-Id': 'req_demo_a78fdc29' }, body: '', outgoing },
  http: { label: '422 · 有错误响应', code: 422, reason: 'Unprocessable Content', duration: 87, headers: { 'Content-Type': 'application/json; charset=utf-8', 'X-Request-Id': 'req_demo_a78fdc29' }, body: '{"error":"VALIDATION_FAILED","message":"region 不受支持","field":"region","field":"regionCode"}', outgoing },
  transport: { label: '连接失败 · 有快照', error: '连接未建立，未收到 HTTP 响应。', duration: 103, outgoing },
  build: { label: '构建失败 · 无快照', error: '无法解析变量 baseUrl，未生成请求地址。' },
  waiting: { label: '等待响应', state: 'waiting' },
  cancelled: { label: '已取消', state: 'cancelled', duration: 53, outgoing },
  idle: { label: '未发送', state: 'idle' },
};

export { method, draftURL, requestBody, examples };
