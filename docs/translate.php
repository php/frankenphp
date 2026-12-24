<?php

# update all translations to match the English docs
# usage: php docs/translate.php [specific-file.md...]
# needs: php with openssl and Gemini API key

const MODEL = 'gemini-2.5-flash';
const SLEEP_SECONDS_BETWEEN_REQUESTS = 10;
const RETRY_DELAYS_IN_SECONDS = [15, 30, 60, 120];
const LANGUAGES = [
    'cn' => 'Chinese',
    'es' => 'Spanish',
    'fr' => 'French',
    'it' => 'Italian',
    'ja' => 'Japanese',
    'pt-br' => 'Portuguese (Brazilian)',
    'ru' => 'Russian',
    'tr' => 'Turkish',
    'vi' => 'Vietnamese',
];
const SYSTEM_PROMPT = <<<'MD'
You are translating the FrankenPHP server documentation from English to other languages.

You will receive the English version (authoritative) and a translation (possibly incomplete or incorrect). Your task is to produce a corrected and complete translation in the target language.

### Rules

* **Structure:** You must not change the structure of the document (headings, code blocks, etc.).
* **Code:** You must not translate code, only comments inside code blocks.
* **General Links:** You must not translate link URLs, only the link text.
* **php.net Exception:** You must rewrite all `php.net` URLs to use their language-agnostic format by removing the language segment (e.g., change `https://www.php.net/manual/en/function.echo.php` to `https://www.php.net/manual/function.echo.php`).
* **Anchors:** The fragment of a link to a heading of another page (e.g., `config.md#translated-anchor`) must match the translated heading of that page, not the English one. Keep the fragment used in the current translation if there is one; otherwise, translate the heading and build the anchor as described below.
* **Same-page Anchors:** Headings are translated, so every link to a heading of the same document (e.g., `#customizing-the-frankenphp-static-build`) must use the anchor GitHub generates from the translated heading (lowercase, spaces replaced by hyphens, punctuation removed).
* **Content Integrity:** You must not add or remove any content; only translate what is present.
* **Accuracy:** You must ensure that the translation is accurate and faithful to the original meaning.
* **Style:** You must write in a natural and fluent style appropriate for technical documentation.
* **Terminology:** You must use the correct terminology for technical terms in the target language; do not translate technical terms if you are unsure.
* **Output:** You must not include any explanations or notes, only the translated document.
MD;

function makeGeminiRequest(string $systemPrompt, string $userPrompt, string $model, string $apiKey): string
{
    $url = "https://generativelanguage.googleapis.com/v1beta/models/$model:generateContent";
    $body = json_encode([
        "systemInstruction" => ["parts" => [["text" => $systemPrompt]]],
        "contents" => [
            ["role" => "user", "parts" => [["text" => $userPrompt]]],
        ],
    ]);

    $response = @file_get_contents($url, false, stream_context_create([
        'http' => [
            'method' => 'POST',
            'header' => "Content-Type: application/json\r\nX-Goog-Api-Key: $apiKey\r\nContent-Length: " . strlen($body) . "\r\n",
            'content' => $body,
            'timeout' => 300,
            // keep the response body on 4xx/5xx, the API error message is the only usable diagnostic
            'ignore_errors' => true,
        ]
    ]));
    if ($response === false) {
        throw new RuntimeException(error_get_last()['message'] ?? 'request failed');
    }

    $data = json_decode($response, true);
    $candidate = $data['candidates'][0] ?? null;
    if ($candidate === null) {
        throw new RuntimeException('no answer: ' . ($data['error']['message'] ?? $response));
    }

    $finishReason = $candidate['finishReason'] ?? 'none';
    if ($finishReason !== 'STOP') {
        throw new RuntimeException("incomplete answer, finishReason: $finishReason");
    }

    return implode('', array_column($candidate['content']['parts'] ?? [], 'text'));
}

function createPrompt(string $language, string $englishFile, string $currentTranslation): array
{
    $languageName = LANGUAGES[$language];

    $userPrompt = "Here is the English version of the document:\n\n```markdown\n$englishFile\n```\n\n";

    if ($currentTranslation === '') {
        $userPrompt .= "This file has no existing translation. Please provide a complete translation in $languageName from scratch:\n\n```markdown\n";
    } else {
        $userPrompt .= "Here is the current translation in $languageName (possibly incomplete or outdated):\n\n```markdown\n$currentTranslation\n```\n\nHere is the corrected and completed translation in $languageName:\n\n```markdown\n";
    }

    return [SYSTEM_PROMPT, $userPrompt];
}

/**
 * @return array{headings: int, codeBlocks: int, fencesClosed: bool}
 */
function getStructure(string $markdown): array
{
    $headings = $codeBlocks = 0;
    $openFence = null;

    foreach (explode("\n", $markdown) as $line) {
        if ($openFence !== null) {
            if (preg_match('/^\s*(`{3,}|~{3,})\s*$/', $line, $matches) && str_starts_with($matches[1], $openFence)) {
                $openFence = null;
            }
        } elseif (preg_match('/^\s*(`{3,}(?=[^`]*$)|~{3,})/', $line, $matches)) {
            $openFence = $matches[1];
            $codeBlocks++;
        } elseif (preg_match('/^#{1,6}\s/', $line)) {
            $headings++;
        }
    }

    return ['headings' => $headings, 'codeBlocks' => $codeBlocks, 'fencesClosed' => $openFence === null];
}

function assertSameStructure(string $englishFile, string $translation): void
{
    $expected = getStructure($englishFile);
    $actual = getStructure($translation);

    if (!$actual['fencesClosed']) {
        throw new RuntimeException('incomplete answer, unclosed code block');
    }

    foreach (['headings' => 'headings', 'codeBlocks' => 'code blocks'] as $key => $label) {
        if ($actual[$key] !== $expected[$key]) {
            throw new RuntimeException("structure mismatch, $actual[$key] $label instead of $expected[$key]");
        }
    }
}

function sanitizeMarkdown(string $markdown): string
{
    $markdown = trim($markdown);
    $markdown = preg_replace('/^\s*```(?:markdown)?\s*\n?/', '', $markdown);
    // a balanced trailing fence belongs to the page, not to the wrapper
    if (!getStructure($markdown)['fencesClosed']) {
        $markdown = preg_replace('/\n?\s*```\s*$/', '', $markdown);
    }

    return trim($markdown) . "\n";
}

function translate(string $language, string $englishFile, string $currentTranslation, string $apiKey): string
{
    [$systemPrompt, $userPrompt] = createPrompt($language, $englishFile, $currentTranslation);

    for ($attempt = 0; ; $attempt++) {
        try {
            $translation = sanitizeMarkdown(makeGeminiRequest($systemPrompt, $userPrompt, MODEL, $apiKey));
            assertSameStructure($englishFile, $translation);

            return $translation;
        } catch (RuntimeException $e) {
            $delay = RETRY_DELAYS_IN_SECONDS[$attempt] ?? throw $e;
            echo "{$e->getMessage()}\nRetrying in $delay seconds...\n";
            sleep($delay);
        }
    }
}

$fileToTranslate = $argv;
array_shift($fileToTranslate);
// the workflow passes all the filenames as a single argument
$fileToTranslate = preg_split('/\s+/', implode(' ', $fileToTranslate), -1, PREG_SPLIT_NO_EMPTY);
$apiKey = $_SERVER['GEMINI_API_KEY'] ?? $_ENV['GEMINI_API_KEY'] ?? '';
if (!$apiKey) {
    echo 'Enter Gemini API key ($GEMINI_API_KEY): ';
    $apiKey = trim(fgets(STDIN));
}

$failures = [];
$files = array_filter(scandir(__DIR__), fn($filename) => str_ends_with($filename, '.md'));
foreach ($files as $file) {
    $englishFile = file_get_contents(__DIR__ . "/$file");
    if ($fileToTranslate && !in_array($file, $fileToTranslate)) {
        continue;
    }

    foreach (LANGUAGES as $language => $languageName) {
        echo "Translating $file to $languageName\n";
        $translationPath = __DIR__ . "/$language/$file";
        $currentTranslation = file_exists($translationPath) ? file_get_contents($translationPath) : '';

        try {
            $translation = translate($language, $englishFile, $currentTranslation, $apiKey);
            echo "Writing translated file to $language/$file\n";
            file_put_contents($translationPath, $translation);
        } catch (RuntimeException $e) {
            echo "Giving up on $language/$file: {$e->getMessage()}\n";
            $failures[] = "$language/$file: {$e->getMessage()}";
        }

        echo "sleeping to avoid rate limiting...\n";
        sleep(SLEEP_SECONDS_BETWEEN_REQUESTS);
    }
}

if ($failures) {
    echo "\nThese pages were not updated:\n- " . implode("\n- ", $failures) . "\n";
    exit(1);
}
