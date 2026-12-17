<?php
// Self-contained SDK test suite (no PHPUnit): boots the stub server, runs
// behavioral assertions, then a gated live test against a real API.
// Run: php tests/run.php   (live: PAYLOADFOX_E2E_BASE/KEY/SOURCE set)
declare(strict_types=1);

require __DIR__ . '/../src/Client.php';

use PayloadFox\ApiError;
use PayloadFox\Client;
use PayloadFox\PayloadEvent;

$pass = 0;
$fail = 0;
function check(string $name, bool $cond, string $detail = ''): void
{
	global $pass, $fail;
	if ($cond) {
		$pass++;
		echo "ok - $name\n";
	} else {
		$fail++;
		echo "FAIL - $name $detail\n";
	}
}

function tmp(string $name): string
{
	return sys_get_temp_dir() . "/payloadfox-stub-{$name}";
}

function cleanStub(string ...$names): void
{
	foreach ($names as $n) {
		@unlink(tmp($n) . '.count');
		@unlink(tmp($n) . '.headers.json');
		@unlink(tmp($n) . '.body');
	}
}

// --- boot stub server ---
cleanStub('ok', 'dup', 'unauth', 'flaky', 'down');
$port = 18099;
$proc = proc_open(
	[PHP_BINARY, '-S', "127.0.0.1:{$port}", __DIR__ . '/stub.php'],
	[0 => ['file', '/dev/null', 'r'], 1 => ['file', '/dev/null', 'w'], 2 => ['file', '/dev/null', 'w']],
	$pipes,
	__DIR__,
);
if (!is_resource($proc)) {
	fwrite(STDERR, "cannot start stub server\n");
	exit(2);
}
$up = false;
for ($i = 0; $i < 50; $i++) {
	$fp = @fsockopen('127.0.0.1', $port, $errno, $errstr, 0.1);
	if ($fp) {
		$up = true;
		fclose($fp);
		break;
	}
	usleep(100000);
}
if (!$up) {
	fwrite(STDERR, "stub server did not start\n");
	proc_terminate($proc);
	exit(2);
}
$base = "http://127.0.0.1:{$port}";
$mk = fn(array $extra = []) => new Client(array_merge(['baseUrl' => $base, 'timeoutMs' => 5000, 'maxRetries' => 3], $extra));

try {
	// publish success + headers
	$acc = $mk()->publishEvent('ok', new PayloadEvent(type: 'order.created', data: ['order_id' => 'O-1'], idempotencyKey: 'k-1'));
	check('publish returns event id', $acc->eventId === 'evt_1' && $acc->success);
	$hdr = json_decode((string) file_get_contents(tmp('ok') . '.headers.json'), true);
	check('publish sends idempotency + type headers', ($hdr['idempotency-key'] ?? '') === 'k-1' && ($hdr['x-payloadfox-event-type'] ?? '') === 'order.created', json_encode($hdr));
	check('publish posts raw data body', trim((string) file_get_contents(tmp('ok') . '.body')) === '{"order_id":"O-1"}');

	// duplicate
	$acc = $mk()->publishEvent('dup', new PayloadEvent(data: []));
	check('duplicate returns stored status', $acc->status === 'duplicate');

	// 401 non-retryable
	try {
		$mk()->publishEvent('unauth', new PayloadEvent(data: []));
		check('401 throws', false);
	} catch (ApiError $e) {
		check('401 non-retryable', $e->status === 401 && !$e->retryable);
	}

	// flaky then success (3 attempts)
	$acc = $mk()->publishEvent('flaky', new PayloadEvent(data: []));
	check('retry-then-success', $acc->eventId === 'evt_9');

	// always 503, maxRetries 2 -> 3 attempts
	try {
		$mk(['maxRetries' => 2])->publishEvent('down', new PayloadEvent(data: []));
		check('503 exhausts', false);
	} catch (ApiError $e) {
		$hits = (int) @file_get_contents(tmp('down') . '.count');
		check('503 retryable + 3 attempts', $e->retryable && $hits === 3, "hits=$hits");
	}

	// getEvent auth
	$ev = $mk(['apiKey' => 'k-secret'])->getEvent('evt_1');
	check('getEvent round trip', ($ev['id'] ?? '') === 'evt_1');
	try {
		$mk()->getEvent('evt_1');
		check('missing key fails', false);
	} catch (ApiError $e) {
		check('missing key 401', $e->status === 401);
	}
	try {
		$mk(['apiKey' => 'k-secret'])->getEvent('missing');
		check('missing event fails', false);
	} catch (ApiError $e) {
		check('missing event 404', $e->status === 404 && !$e->retryable);
	}

	// constructor validation
	try {
		new Client([]);
		check('empty baseUrl fails', false);
	} catch (\InvalidArgumentException $e) {
		check('empty baseUrl fails', true);
	}

	// live test (gated)
	$lbase = getenv('PAYLOADFOX_E2E_BASE');
	$lkey = getenv('PAYLOADFOX_E2E_KEY');
	$lsrc = getenv('PAYLOADFOX_E2E_SOURCE');
	if ($lbase && $lkey && $lsrc) {
		$c = new Client(['baseUrl' => $lbase, 'apiKey' => $lkey]);
		$acc = $c->publishEvent($lsrc, new PayloadEvent(type: 'sdk.e2e', data: ['hello' => 'php-sdk'], idempotencyKey: 'php-sdk-live-1'));
		$ev = $c->getEvent($acc->eventId);
		check('live publish round-trip', $acc->success && ($ev['id'] ?? '') === $acc->eventId, $acc->eventId);
	} else {
		echo "skip - live (env not set)\n";
	}
} finally {
	proc_terminate($proc);
	proc_close($proc);
	cleanStub('ok', 'dup', 'unauth', 'flaky', 'down');
}

echo "---\npass=$pass fail=$fail\n";
exit($fail > 0 ? 1 : 0);
