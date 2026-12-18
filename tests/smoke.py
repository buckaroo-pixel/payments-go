"""Run against a fresh docker compose stack: python tests/smoke.py"""
import concurrent.futures
import json
import os
import subprocess
import time
import urllib.request
import urllib.error

BASE = os.environ.get('PAYMENTS_BASE_URL', 'http://localhost:8081')
def request(path, body=None, key=None):
    headers = {'Content-Type': 'application/json'}
    if key: headers['Idempotency-Key'] = key
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode() if body is not None else None, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=15) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as error:
        return error.code, json.load(error)

def captcha_token():
    code, captcha = request('/api/captcha')
    assert code == 200 and captcha['image'].startswith('data:image/png;base64,')
    # Only the local integration test has access to the private Compose Redis.
    answer = subprocess.check_output(['docker','compose','exec','-T','redis','redis-cli',
                                      'GET','captcha:' + captcha['id']], text=True).strip()
    body = {'id': captcha['id'], 'answer': answer}
    code, result = request('/api/captcha/verify', body)
    assert code == 200, result
    assert request('/api/captcha/verify', body)[0] == 422
    return result['captcha_token']

def create(order, key):
    return request('/api/payments', {
        'order_id': order,
        'captcha_token': captcha_token(),
    }, key)

def wait_payment(payment_id, status):
    deadline = time.monotonic() + 90
    while time.monotonic() < deadline:
        code, result = request('/api/payments/' + payment_id)
        assert code == 200, result
        if result['status'] == status: return result
        time.sleep(0.5)
    raise AssertionError(result)

def sql(query):
    return subprocess.check_output(['docker','compose','exec','-T','postgres','psql','-U','demo','-d','payments','-Atc',query], text=True).strip()

assert request('/api/payments', {'order_id': 'order-1'}, 'no-captcha')[0] == 422
with urllib.request.urlopen(BASE + '/checkout', timeout=15) as page:
    assert page.status == 200 and '<form id="checkout">' in page.read().decode()

with concurrent.futures.ThreadPoolExecutor(max_workers=10) as pool:
    results = list(pool.map(lambda _: create('order-1', 'test-key-1'), range(20)))
assert sorted(code for code, _ in results) == [202] + [409] * 19, results
payment = next(result for code, result in results if code == 202)
assert create('order-1', 'test-key-1')[0] == 409
p = wait_payment(payment['id'], 'succeeded')
assert p['attempts'] == 2, p  # mock committed debit, then returned 503 once
subprocess.run(['docker', 'compose', 'exec', '-T', 'api', 'test', '-s',
                '/receipts/' + p['id'] + '.pdf'], check=True)
with urllib.request.urlopen(BASE + '/api/payments/' + p['id'] + '/receipt', timeout=15) as receipt:
    assert receipt.headers['Content-Disposition'].startswith('attachment;')
    assert receipt.headers.get_content_type() == 'application/pdf'
    assert receipt.read().startswith(b'%PDF-')
assert create('order-1', 'different-key')[0] == 409
assert create('order-2', 'test-key-1')[0] == 409
assert sql("SELECT count(*) FROM provider.charges WHERE status='succeeded'") == '1'
assert sql("SELECT count(*) FROM payments WHERE order_id='order-1'") == '1'

# RabbitMQ unavailable: API still accepts payment into the durable outbox.
subprocess.run(['docker','compose','stop','rabbitmq'], check=True)
try:
    code, second = create('order-2', 'test-key-2')
    assert code == 202, (code, second)
finally:
    subprocess.run(['docker','compose','start','rabbitmq'], check=True)
wait_payment(second['id'], 'succeeded')
code, declined = create('order-3', 'test-key-3')
assert code == 202
wait_payment(declined['id'], 'failed')
assert request('/api/payments/' + declined['id'] + '/receipt')[0] == 404
assert sql("SELECT count(*) FROM provider.charges WHERE status='succeeded'") == '2'
print('PASS: concurrent duplicates, key conflict, lost result after debit, outbox recovery, decline')

# Shop checkout must verify the phone before issuing a QR, and wait for confirmation.
phone = '+79991234567'
code, challenge = request('/api/phone-code', {'phone': phone})
assert code == 200 and len(challenge['demo_code']) == 6, challenge

def create_sbp(phone_code):
    return request('/api/payments', {
        'items': {'order-1': 1},
        'shop_order': True,
        'method': 'sbp',
        'receipt_email': 'buyer@example.com',
        'phone': phone,
        'phone_challenge': challenge['id'],
        'phone_code': phone_code,
        'captcha_token': captcha_token(),
    }, 'test-sbp')

wrong_code = '000001' if challenge['demo_code'] == '000000' else '000000'
assert create_sbp(wrong_code)[0] == 422
code, sbp = create_sbp(challenge['demo_code'])
assert code == 202 and sbp['status'] == 'awaiting_sbp', sbp
path = '/api/payments/' + sbp['id']
with urllib.request.urlopen(BASE + path + '/qr', timeout=15) as qr:
    assert qr.headers.get_content_type() == 'image/png'
    assert qr.read(8) == bytes([137, 80, 78, 71, 13, 10, 26, 10])
assert sql("SELECT count(*) FROM outbox WHERE payment_id='" + sbp['id'] + "'") == '0'
assert request(path + '/confirm-sbp', {})[0] == 202
assert request(path + '/confirm-sbp', {})[0] == 202
wait_payment(sbp['id'], 'succeeded')
deadline = time.monotonic() + 30
while time.monotonic() < deadline:
    code, payment = request(path)
    assert code == 200, payment
    if payment.get('receipt_email_status') == 'sent':
        break
    time.sleep(0.5)
else:
    raise AssertionError(payment)
mailpit = os.environ.get('MAILPIT_BASE_URL', 'http://localhost:8025')
with urllib.request.urlopen(mailpit + '/api/v1/messages', timeout=15) as inbox:
    messages = json.load(inbox)['messages']
assert any(message['MessageID'].strip('<>') == sbp['id'] + '@payments.example'
           and any(address['Address'] == 'buyer@example.com' for address in message['To'])
           for message in messages), messages
import email
message = next(m for m in messages if m['MessageID'].strip('<>') == sbp['id'] + '@payments.example')
with urllib.request.urlopen(mailpit + '/api/v1/message/' + message['ID'] + '/raw', timeout=15) as raw:
    mail = email.message_from_bytes(raw.read())
pdf = next(part for part in mail.walk() if part.get_content_type() == 'application/pdf')
with urllib.request.urlopen(BASE + path + '/receipt', timeout=15) as receipt:
    assert pdf.get_payload(decode=True) == receipt.read()
print('PASS: phone verification, QR confirmation, receipt in Mailpit')