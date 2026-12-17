<?php
// Stub server for the SDK test suite (run via `php -S`).
// Behavior is selected by the source key in the path.
declare(strict_types=1);

$tmp = sys_get_temp_dir();
$path = parse_url($_SERVER['REQUEST_URI'] ?? '/', PHP_URL_PATH) ?: '/';

function jsonOut(int $code, array $data, array $headers = []): void
{
	http_response_code($code);
	header('Content-Type: application/json');
	foreach ($headers as $k => $v) {
		header("$k: $v");
	}
	echo json_encode($data);
}

function hitCount(string $name): int
{
	$f = sys_get_temp_dir() . "/payloadfox-stub-{$name}.count";
	$n = is_file($f) ? (int) file_get_contents($f) : 0;
	file_put_contents($f, (string) ($n + 1));
	return $n + 1;
}

function recordHeaders(string $name): void
{
	$h = [];
	foreach ($_SERVER as $k => $v) {
		if (str_starts_with($k, 'HTTP_')) {
			$h[strtolower(str_replace('_', '-', substr($k, 5)))] = $v;
		}
	}
	if (isset($_SERVER['CONTENT_TYPE'])) {
		$h['content-type'] = $_SERVER['CONTENT_TYPE'];
	}
	file_put_contents(sys_get_temp_dir() . "/payloadfox-stub-{$name}.headers.json", json_encode($h));
}

if (preg_match('#^/v1/sources/([^/]+)/events$#', $path, $m) && $_SERVER['REQUEST_METHOD'] === 'POST') {
	$key = $m[1];
	recordHeaders($key);
	file_put_contents(sys_get_temp_dir() . "/payloadfox-stub-{$key}.body", file_get_contents('php://input'));
	switch ($key) {
		case 'ok':
			jsonOut(202, ['success' => true, 'event_id' => 'evt_1', 'status' => 'accepted', 'received_at' => '2026-01-01T00:00:00Z']);
			break;
		case 'dup':
			jsonOut(202, ['success' => true, 'event_id' => 'evt_1', 'status' => 'duplicate', 'received_at' => '2026-01-01T00:00:00Z']);
			break;
		case 'unauth':
			jsonOut(401, ['error' => 'invalid signature']);
			break;
		case 'flaky':
			if (hitCount('flaky') < 3) {
				jsonOut(500, ['error' => 'boom']);
			} else {
				jsonOut(202, ['success' => true, 'event_id' => 'evt_9', 'status' => 'accepted', 'received_at' => '2026-01-01T00:00:00Z']);
			}
			break;
		case 'down':
			hitCount('down');
			jsonOut(503, ['error' => 'down'], ['Retry-After' => '0']);
			break;
		default:
			jsonOut(404, ['error' => 'unknown source']);
	}
	exit;
}

if (preg_match('#^/v1/events/([^/]+)$#', $path, $m) && $_SERVER['REQUEST_METHOD'] === 'GET') {
	$auth = $_SERVER['HTTP_AUTHORIZATION'] ?? '';
	if ($auth !== 'Bearer k-secret') {
		jsonOut(401, ['error' => 'invalid api key']);
		exit;
	}
	if ($m[1] === 'missing') {
		jsonOut(404, ['error' => 'event not found']);
		exit;
	}
	jsonOut(200, ['id' => $m[1], 'event_type' => 'order.created']);
	exit;
}

jsonOut(404, ['error' => 'not found']);
