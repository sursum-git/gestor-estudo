param(
    [string]$BaseUrl = 'http://127.0.0.1:3000',
    [int]$DiaEscolarID = 0,
    [int]$MatriculaID = 0,
    [string]$DataRegistro = ''
)

# A chave não é gravada no arquivo de resultado nem na linha de comando.
$segredo = Read-Host 'Cole a chave de integração e pressione Enter' -AsSecureString
$ponteiro = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($segredo)
$chave = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ponteiro)
[Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ponteiro)
$segredo.Dispose()
$resultado = [System.Collections.Generic.List[string]]::new()
$contexto = @()
$cabecalho = @{ Authorization = "Bearer $chave" }

function Testar-Consulta([string]$Caminho) {
    try {
        $resposta = Invoke-WebRequest -UseBasicParsing -Uri ($BaseUrl + $Caminho) -Headers $cabecalho -Method Get -ErrorAction Stop
        $dados = ConvertFrom-Json -InputObject $resposta.Content
        $quantidade = if ($null -eq $dados) { 0 } else { @($dados).Count }
        if ($Caminho -eq '/api/contexto' -and $null -ne $dados) { $script:contexto = @($dados) }
        $script:resultado.Add("GET $Caminho : HTTP $($resposta.StatusCode); registros: $quantidade")
    } catch {
        $status = if ($_.Exception.Response) { [int]$_.Exception.Response.StatusCode } else { 'sem resposta HTTP' }
        $script:resultado.Add("GET $Caminho : falhou ($status)")
    }
}

function Testar-Rejeicao([string]$Nome, [string]$Caminho, [string]$Metodo, [hashtable]$Headers, [string]$Corpo, [int]$Esperado) {
    try {
        $argumentos = @{ Uri = ($BaseUrl + $Caminho); Headers = $Headers; Method = $Metodo; UseBasicParsing = $true; ErrorAction = 'Stop' }
        if ($Corpo) { $argumentos.Body = $Corpo; $argumentos.ContentType = 'application/json' }
        $r = Invoke-WebRequest @argumentos
        $status = [int]$r.StatusCode
    } catch {
        $status = if ($_.Exception.Response) { [int]$_.Exception.Response.StatusCode } else { 0 }
    }
    $conclusao = if ($status -eq $Esperado) { 'OK' } else { 'FALHOU' }
    $script:resultado.Add("$Nome : HTTP $status; esperado $Esperado; $conclusao")
}

try {
    Testar-Consulta '/api/contexto'
    Testar-Consulta '/api/agenda'
    Testar-Rejeicao 'Token inválido' '/api/agenda' 'Get' @{ Authorization = 'Bearer chave-invalida-para-teste' } '' 401
    Testar-Rejeicao 'Proposta com dia inválido' '/api/agenda' 'Post' $cabecalho '{"dia_id":0,"tipo":"Lição de casa","titulo":"Teste de validação"}' 400
    if ($DiaEscolarID -gt 0) {
        $diaPermitido = @($contexto | Where-Object { $_.dia_id -eq $DiaEscolarID }).Count -gt 0
        if (-not $diaPermitido) {
            $resultado.Add('Proposta valida: dia nao consta no contexto autorizado; nenhuma proposta enviada.')
        } else {
            $corpo = @{ dia_id = $DiaEscolarID; tipo = 'Outro'; titulo = 'TESTE API - proposta temporaria'; detalhes = 'Registro de teste para revisao do responsavel.' } | ConvertTo-Json -Compress
            try {
                $r = Invoke-WebRequest -UseBasicParsing -Uri ($BaseUrl + '/api/agenda') -Headers $cabecalho -Method Post -ContentType 'application/json' -Body $corpo -ErrorAction Stop
                $proposta = ConvertFrom-Json -InputObject $r.Content
                $resultado.Add("Proposta valida: HTTP $($r.StatusCode); ID $($proposta.id); situacao pendente de revisao.")
            } catch {
                $status = if ($_.Exception.Response) { [int]$_.Exception.Response.StatusCode } else { 'sem resposta HTTP' }
                $resultado.Add("Proposta valida: falhou ($status)")
            }
        }
    }
    if ($MatriculaID -gt 0 -and $DataRegistro -ne '') {
        $matricula = @($contexto | Where-Object { $_.matricula_id -eq $MatriculaID })
        $diaExistente = @($matricula | Where-Object { $_.data -eq $DataRegistro -and $_.dia_id -gt 0 })
        if ($matricula.Count -eq 0) {
            $resultado.Add('Proposta por data: matricula indisponivel; nenhuma proposta enviada.')
        } elseif ($diaExistente.Count -gt 0) {
            $resultado.Add('Proposta por data: dia ja existe; nenhuma proposta enviada.')
        } else {
            $corpo = @{ matricula_id = $MatriculaID; data_registro = $DataRegistro; tipo = 'Outro'; titulo = 'TESTE API - criacao automatica do dia'; detalhes = 'Registro ficticio para teste, sem presenca informada.' } | ConvertTo-Json -Compress
            try {
                $r = Invoke-WebRequest -UseBasicParsing -Uri ($BaseUrl + '/api/agenda') -Headers $cabecalho -Method Post -ContentType 'application/json' -Body $corpo -ErrorAction Stop
                $proposta = ConvertFrom-Json -InputObject $r.Content
                $resultado.Add("Proposta por data: HTTP $($r.StatusCode); ID $($proposta.id); pendente de revisao; dia nao constava no contexto.")
            } catch {
                $status = if ($_.Exception.Response) { [int]$_.Exception.Response.StatusCode } else { 'sem resposta HTTP' }
                $resultado.Add("Proposta por data: falhou ($status)")
            }
        }
    }
    $arquivo = Join-Path $PSScriptRoot 'resultado-teste-api.txt'
    $resultado | Set-Content -LiteralPath $arquivo -Encoding UTF8
    $resultado | ForEach-Object { Write-Host $_ }
    Write-Host "Resultado sem dados pessoais salvo em: $arquivo"
} finally {
    $cabecalho.Clear()
    $chave = $null
}
