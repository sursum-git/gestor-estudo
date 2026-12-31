# Gestor de Estudos no Oracle Cloud

## 1. Conta e máquina

Faça o [cadastro oficial](https://www.oracle.com/cloud/free/) e ative a autenticação multifator. Confirme a região e a oferta antes de criar recursos. Use apenas itens marcados **Always Free** e confira a estimativa de custos, inclusive disco, IP e tráfego. A disponibilidade varia. Uma VM ociosa pode ser recuperada pela Oracle. [Limites oficiais](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm).

Escolha Ubuntu 24.04 LTS em uma VM compatível com Always Free. Se houver disponibilidade, prefira Ampere A1 com 1 OCPU e 6 GB de RAM para compilar o projeto. O Docker compila na arquitetura da VM. Use uma chave SSH exclusiva, IP público e sub-rede com rota para Internet. Libere TCP 80 e 443 nas regras de rede da Oracle e no firewall da VM. Restrinja SSH ao IP de administração. Mantenha 3000 fechada. Preserve as regras de rede essenciais da Oracle.

Aponte um nome DNS sob seu controle para o IP público, por exemplo um subdomínio gratuito de DNS dinâmico. Só configure AAAA se o IPv6 público funcionar. O Caddy emite e renova o certificado HTTPS quando o DNS e as portas estão acessíveis.

## 2. Preparação do servidor

Instale [Docker Engine e Compose para Ubuntu](https://docs.docker.com/engine/install/ubuntu/). O procedimento usa o usuário ubuntu com acesso ao Docker, que equivale a controle administrativo da VM. Na VM, como ubuntu, configure a pasta uma única vez. Use o nome DNS sem protocolo nem caminho.

```bash
umask 077
mkdir -p "$HOME/gestor"
cd "$HOME/gestor"
read -rp 'Nome DNS do serviço ' dominio
if [ ! -e .env ]; then
  printf 'SITE_HOST=%s\nGESTOR_SENHA=%s\n' "$dominio" "$(openssl rand -hex 24)" > .env
fi
chmod 600 .env
```

Guarde o valor de GESTOR_SENHA em um gerenciador de senhas. Ele é a senha de admin. Nunca reutilize a senha do ambiente de teste. Mantenha o arquivo apenas no servidor.

O administrador é a conta especial `admin`. Em uma instalação nova, sua senha inicial vem de `GESTOR_SENHA`. Quando ela for alterada pelo próprio administrador, a nova credencial protegida ficará no banco e a senha antiga do `.env` deixará de valer; preserve o banco nos backups. Uma instalação nova não leva crianças, matrículas, tarefas, fotos ou contas de responsáveis; a biblioteca BNCC acompanha o programa. Configure senhas diretamente no `.env` privado do servidor, sem colocá-las no pacote ou no Git. Configure também as variáveis SMTP e push necessárias nesse arquivo: as configurações e credenciais do computador local não são copiadas automaticamente.

O fuso padrão é `America/Sao_Paulo`. Para outro fuso, defina `GESTOR_TZ` no `.env` antes de iniciar o serviço; isso afeta os horários de estudo e de envio dos avisos.

## 3. Primeira publicação

Em um computador com acesso SSH à VM, na raiz do projeto com as alterações já commitadas, confirme a identidade da VM pelo console da Oracle e substitua o endereço abaixo.

```bash
destino=ubuntu@IP_DA_VM
scp deploy/deploy.sh "$destino:gestor/deploy.sh"
git archive HEAD |
  ssh "$destino" 'bash "$HOME/gestor/deploy.sh"'
```

O script usa o volume persistente gestor_dados, executa testes antes de substituir a aplicação e aguarda a verificação de saúde. A primeira instalação cria um banco vazio. A atualização preserva o volume. Nunca use docker compose down -v nesse projeto. Na VM, confira o resultado.

```bash
cd "$HOME/gestor/current"
docker compose --env-file ../.env -p gestor ps
curl -fsS "https://$(sed -n 's/^SITE_HOST=//p' ../.env)/login" >/dev/null
```

Entre como admin e valide a separação dos usuários com dados fictícios antes de inserir dados reais.

## 4. Atualizações pelo GitHub

O fluxo em .github/workflows/oracle.yml testa a main. A publicação fica desligada até que a variável de **repositório** OCI_DEPLOY seja true. Proteja a main, revise mudanças e configure aprovação do ambiente production quando disponível.

Para usar a automação, o executor precisa de uma rota SSH autorizada até a VM. Se não houver origem segura para o executor, mantenha a publicação desligada e use o passo 3. Não abra o SSH para a Internet inteira. Confira a franquia de minutos do GitHub Actions.

Crie uma chave exclusiva para implantação. Em authorized_keys, restrinja a chave de automação com o prefixo `restrict,command="bash /home/ubuntu/gestor/deploy.sh"`. Essa chave ainda permite trocar o código e a configuração Docker. Guarde-a como credencial administrativa. Configure no ambiente production os segredos OCI_HOST (endereço SSH), OCI_SSH_KEY (chave privada exclusiva) e OCI_KNOWN_HOSTS (linha completa do host verificada por um canal confiável). Não envie chaves no chat. Ative OCI_DEPLOY e execute o fluxo na main. A senha do administrador fica na VM.

## 5. Backup externo

Antes de usar dados reais, instale sqlite3 e restic na VM. Escolha um repositório remoto privado do [Restic](https://restic.readthedocs.io/en/stable/030_preparing_a_new_repo.html) e confira custos e capacidade. O backup inclui fotos, contas e informações sensíveis. Defina RESTIC_REPOSITORY, RESTIC_PASSWORD_FILE e as credenciais do destino em /etc/gestor-backup.env com permissões 600 e proprietário root. Guarde uma cópia da senha fora da VM.

Copie deploy/backup.sh para /usr/local/sbin/gestor-backup com proprietário root e modo 700. Em um shell root execute uma vez, após a primeira publicação, usando um repositório novo.

```bash
set -a
source /etc/gestor-backup.env
set +a
restic init
/usr/local/sbin/gestor-backup
restic snapshots
restic check
```

Para agendar a execução diária, adicione ao crontab do root e monitore o resultado.

```cron
15 3 * * * /bin/bash -c 'set -a; source /etc/gestor-backup.env && /usr/local/sbin/gestor-backup'
```

Teste a restauração em diretório privado separado com `restic restore latest --target /root/teste-gestor`. Confira a integridade com `sqlite3 /root/teste-gestor/gestor.db 'PRAGMA integrity_check;'`. Para recuperar o serviço, pare o contêiner app, preserve o volume antigo completo e restaure em um volume vazio com o arquivo gestor.db pertencente ao UID e GID 10001 e modo 600. Não misture o banco restaurado com arquivos WAL antigos. Confira periodicamente espaço livre, retenção e uso do armazenamento remoto.
