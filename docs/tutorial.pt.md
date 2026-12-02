# Tutorial do Grafuria

O Grafuria serve para **desenhar grafos e ver algoritmos trabalhando sobre eles**, passo a passo, na tela.

Os algoritmos são escritos em **Lua**.

Ele é feito para **prototipar, testar, validar, experimentar e aprender**: ver o algoritmo pensar, rascunhar ideias, achar os casos em que ele falha. **Não** é feito para medir desempenho: os tempos medidos aqui incluem o interpretador e o desenho. Quando um algoritmo estiver maduro, a versão para aplicar e medir é escrita à parte, numa linguagem compilada (foi o que aconteceu com o Nemertea, medido em C++).

Este tutorial tem duas partes:

1. **Usar o Grafuria**: abrir, rodar algoritmos prontos, desenhar e salvar grafos.
2. **Escrever o seu primeiro algoritmo**, em Lua.

*Read this tutorial in English: [English version](tutorial.en.md).*

---

## 1. Instalar e abrir

O Grafuria é **um programa só**, o `grafuria` (no Windows, `grafuria.exe`). Ele precisa ficar na mesma pasta que as pastas `graphs/` (os grafos) e `algorithms/` (os algoritmos).

O jeito mais fácil é baixar o pacote pronto do seu sistema na [página de Releases](https://github.com/saulopz/grafuria/releases) e descompactar em qualquer lugar. Ele já traz o programa e as duas pastas.

Na primeira vez, o sistema pode desconfiar, porque o programa não é assinado:

- **macOS** ("não pode ser verificado"): clique com o botão direito no programa e escolha *Abrir*.
- **Windows** ("O Windows protegeu o computador"): clique em *Mais informações* e depois em *Executar assim mesmo*.

Se preferir gerar o programa a partir do código, instale o [Go](https://go.dev/dl/) e, na pasta do Grafuria, rode uma vez:

```sh
go build -o grafuria ./cmd/grafuria
```

Para **abrir**, na pasta do Grafuria:

```sh
./grafuria
```

No Windows: `grafuria.exe`. Também dá para abrir com **duplo clique**: o Grafuria encontra as pastas ao lado dele.

O navegador abre sozinho. Se não abrir, copie o endereço que aparece no terminal (algo como `http://127.0.0.1:8765/`).

Para fechar, basta fechar a aba: uns 10 segundos depois que a última página do Grafuria (incluindo o tutorial) é fechada, ele se encerra sozinho. Recarregar a página não conta. Pelo terminal, **Ctrl+C** encerra na hora.

Abrir o Grafuria de novo enquanto ele já está rodando só abre o navegador nele, sem criar outro.

> **Só na sua máquina.** Os algoritmos rodam código de verdade no seu computador. Por isso o Grafuria só aceita conexões do próprio computador. Não tente colocá-lo na internet.

---

## 2. A tela

![A tela do Grafuria com o dodecaedro carregado](img/pt/screen.png)

- **À esquerda**, a área do grafo. A roda do mouse dá zoom; arrastar o fundo move a vista.
- **Embaixo**, o **log**: as mensagens que o algoritmo escreve.
- **À direita**, o painel:
  - no topo, o **idioma** da interface (português ou inglês). Ele segue o navegador, e a escolha feita ali fica guardada;
  - **Grafo**: abrir, salvar e criar grafos. O botão **ⓘ**, ao lado da lista, mostra a descrição do grafo (de onde ele vem, o que os pesos significam) e deixa escrevê-la; ele fica preenchido quando há descrição.
  - **Execução**: escolher o algoritmo e controlar a execução.
  - **Seleção**: detalhes do vértice ou aresta selecionado.
  - **Parâmetros**: os parâmetros do algoritmo, que você pode mudar ali mesmo.
  - **Visualização**: opções de visualização.

---

## 3. Rodar um algoritmo pronto

1. Em **Grafo → Abrir**, escolha `dodecahedron.json`.
2. Em **Execução → Algoritmo**, escolha `nemertea`.
3. Aperte **Executar**.

Foi rápido demais? Arraste **Velocidade** para 3 e aperte **Executar** de novo. Agora dá para acompanhar:

![O Nemertea rodando devagar](img/pt/running.png)

### O que as cores querem dizer

| Cor | Estado | Significado |
|---|---|---|
| Amarelo | `NONE` | ainda não foi tocado |
| Azul | `TESTING` | sendo testado agora |
| Preto (aresta grossa) | `ACTIVE` | faz parte da resposta |
| Laranja (vértice em losango, aresta tracejada) | `INVALID` | descartado |

Quem escolhe essas cores é o algoritmo: ele muda o **estado** de cada vértice e aresta.

### A área conquistada

Marque **Visualização → Preencher ciclo fechado**. Sempre que as arestas pretas (`ACTIVE`) formarem **um ciclo fechado**, a região dentro dele fica hachurada. No Nemertea, é a área já conquistada: dá para ver o ciclo crescer. Enquanto o ciclo está aberto (no meio de um desvio), nada é pintado.

![A área conquistada pelo Nemertea, hachurada](img/pt/area.png)

Funciona com qualquer algoritmo que marque o seu ciclo como `ACTIVE`. Só faz sentido quando o desenho do grafo não tem arestas se cruzando, como o dodecaedro. Num desenho em que o ciclo se cruza, o preenchimento vira um mosaico. A opção fica lembrada no navegador.

### O resultado

Quando o algoritmo termina, o quadro de status mostra **✓ Resolvido** (resolvido) ou **✗ Não resolvido** (não resolvido). Logo abaixo aparece um resumo:

- **Passos**: quantos passos (`app:step()`) o algoritmo deu. Diferente do tempo, não depende do computador nem da velocidade: serve para comparar execuções do mesmo algoritmo. Para comparar algoritmos diferentes, cuidado: cada autor escolhe onde chamar o `step()`, então os passos só se comparam se os dois seguem o mesmo critério.
- **Tempo**: o tempo que o algoritmo informou. Na interface ele inclui desenho e pausas, então é só uma referência: para medir, use o modo headless.
- **Arestas pretas**: a conferência das arestas pretas, como o **Conferir** faz. Ela só aparece nos algoritmos que pedem (veja "A descrição e a conferência", na seção 5). Se o algoritmo diz que resolveu e a conferência discorda, há um defeito no algoritmo. Repare que ela fala do **desenho**, não do grafo: "as arestas pretas não são um ciclo hamiltoniano" não quer dizer que o grafo não tenha um. Uma heurística como o Nemertea, quando falha, só pode dizer "não encontrei". Afirmar que um grafo **não** tem ciclo hamiltoniano exige prova: uma busca exaustiva, como a do `hamilton-brute`, ou um argumento sobre a estrutura do grafo.
- **Semente**: a semente do sorteio desta execução.
- **Copiar comando headless**: copia o comando que repete **exatamente** esta execução no terminal (na pasta do Grafuria). Serve, por exemplo, para guardar e estudar um caso em que o algoritmo falhou. Se o grafo tiver mudanças não salvas, salve-o antes, para o comando valer.

![O dodecaedro resolvido: o ciclo hamiltoniano em preto](img/pt/solved.png)

### Os botões

- **Executar**: começa. Se estiver em pausa, continua.
- **Pausar**: pausa.
- **Parar**: interrompe.
- **Limpar**: apaga as cores e o log, deixando o grafo como estava.
- **Rascunho** e **Conferir**: veja a próxima seção.

### Rascunhar à mão: Rascunho e Conferir

Às vezes a gente quer testar uma ideia: "e se o ciclo passasse por aqui em vez de ali?". No papel, isso vira rabisco. No Grafuria, aperte **Rascunho**: o fundo vira papel quadriculado, e os cliques passam a marcar.

- **Clique** num vértice ou aresta: marca como `ACTIVE` (preto). Clicar de novo desmarca.
- **Shift+clique**: risca, como `INVALID` (descartado).
- **Ctrl+Z** desfaz a última marca, quantas vezes quiser; **Ctrl+Y** refaz.

Dá para rascunhar num grafo limpo ou em cima do resultado de um algoritmo. Enquanto o Rascunho está ligado, o grafo não pode ser editado (os cliques são marcas). **Executar** e **Limpar** desligam o Rascunho.

O **Conferir** responde se as arestas pretas formam um **ciclo hamiltoniano**, um **caminho hamiltoniano**, ou nenhum dos dois (ele confere o desenho, não o grafo), e nesse caso diz o porquê: quais vértices ficaram de fora, quais têm mais de duas arestas marcadas, ou se o desenho se partiu em pedaços. Em grafos dirigidos, ele também confere o sentido das setas. Funciona com ou sem o Rascunho: serve para conferir a resposta de um algoritmo.

Um bom exercício: abra o `dodecahedron.json`, ligue o Rascunho e tente achar um ciclo à mão. É o quebra-cabeça que Hamilton inventou em 1857. Com **Visualização → Preencher ciclo fechado** marcado, a área se preenche quando o ciclo fecha.

### O log

As mensagens dos algoritmos começam com um **símbolo**, como `#` ou `$`.

Em **Visualização → Símbolos do log** você escolhe quais símbolos aparecem. Com `#$`, aparecem os dois. Só `#` esconde os detalhes marcados com `$`.

### Dica para aulas

Dá para abrir o Grafuria já com grafo e algoritmo escolhidos, pelo endereço:

```
http://127.0.0.1:8765/?graph=dodecahedron.json&algorithm=nemertea&play=1
```

O `play=1` já começa a execução.

---

## 4. Desenhar um grafo

Aperte **Novo grafo** para começar do zero.

| Para… | Faça |
|---|---|
| criar um vértice | **clique duplo** no espaço vazio |
| ligar dois vértices | **clique** no primeiro, depois **Shift+clique** no segundo |
| mover | **arraste** o vértice |
| apagar | selecione e aperte **Delete** |
| desfazer / refazer | **Ctrl+Z** / **Ctrl+Y**, ou os botões **Desfazer** e **Refazer** (as cores de uma execução voltam junto) |
| arrumar o desenho | escolha **Molas**, **Círculo** ou **Grade** e aperte **Organizar**; Ctrl+Z desfaz |
| dar nome a um vértice | selecione e escreva em **Seleção → Nome** |
| mudar o peso de uma aresta | clique na aresta e escreva em **Seleção → Peso** |

As **molas** aproximam os vértices ligados e afastam os outros, e costumam revelar a forma do grafo. Um arquivo sem posições (todos os vértices no mesmo ponto, comum em grafos gerados por outros programas) abre já arrumado em círculo.

![Uma "casinha" desenhada à mão, com o vértice do telhado selecionado](img/pt/drawing.png)

Marque **Dirigido** para um grafo dirigido (as arestas ganham setas). Num grafo dirigido:

- pode haver ida e volta entre dois vértices, A → B e B → A: as duas aparecem em curva;
- pode haver **laço**, uma aresta do vértice para ele mesmo: selecione o vértice e dê **Shift+clique** nele mesmo;
- ao selecionar uma aresta, o botão **⇄ Inverter** inverte a seta.

Transformar um grafo não dirigido em dirigido sempre funciona: cada aresta vira uma seta, no sentido em que foi criada (use o **Inverter** para acertar as que ficarem ao contrário). O caminho inverso só é aceito se não houver ida e volta nem laços; senão, o Grafuria diz quais atrapalham.

Para **salvar**, escreva um nome no campo ao lado de **Salvar** (por exemplo `casa`) e aperte **Salvar**. O arquivo vai para a pasta `graphs/`, como `casa.json`.

Arquivos `.hcp` (o formato do [FHCP Challenge Set](https://sites.flinders.edu.au/flinders-hamiltonian-cycle-project/fhcp-challenge-set/), com grafos difíceis para o ciclo hamiltoniano) também podem ir para `graphs/`: aparecem na lista e abrem direto, com os vértices em círculo (o formato não guarda posições). Ao salvar, o Grafuria grava uma cópia `.json` e não mexe no `.hcp`.

Enquanto um algoritmo roda, a edição fica travada.

---

## 5. Seu primeiro algoritmo

### A ideia: um passeio guloso

Vamos escrever um algoritmo simples:

1. Começa num vértice.
2. Vai para um vizinho **ainda não visitado**.
3. Repete, até não ter mais para onde ir.

Se visitar **todos** os vértices, encontrou um **caminho hamiltoniano**: um caminho que passa por todos os vértices, uma vez cada.

Ele é "guloso" porque pega o primeiro vizinho livre que encontra, sem pensar no futuro. Às vezes acerta, às vezes trava no meio.

### Onde ficam os algoritmos

Na pasta `algorithms/`. Cada algoritmo é **uma pasta**, e o nome da pasta é o nome do algoritmo.

O algoritmo deste tutorial já está pronto em `algorithms/walk/`:

- `main.lua`: o código, por onde o algoritmo começa;
- `params.json`: os **parâmetros**;
- `algorithm.json`: a **descrição** do algoritmo e o que conferir no fim (veja adiante).

Para criar o seu, crie uma pasta nova dentro de `algorithms/` com um `main.lua`. Ela aparece na lista assim que você recarregar a página. Algoritmos maiores podem ter outros arquivos `.lua` na mesma pasta e carregá-los com `require "nome"` (veja o Nemertea: `algorithms/nemertea/`).

### O código, por partes

O Grafuria entrega ao seu algoritmo dois objetos prontos:

- **`app`**: o Grafuria em si. Dá acesso ao grafo, ao log, à velocidade.
- **`State`**: os estados (`State.NONE`, `State.TESTING`, `State.ACTIVE`, `State.INVALID`).

**Escolher onde começar.** O parâmetro `start` vem do `params.json`. Se for `-1`, sorteamos um vértice:

```lua
local start
if app:get_var("start") == -1 then
    start = app:get_vertex(math.random(1, app:get_vertex_size())) -- Lua: 1..n
else
    start = app:get_vertex_by_id(app:get_var("start"))
end
```

Repare: `get_vertex` usa a **posição** do vértice na lista (em Lua, de 1 a n), e `get_vertex_by_id` usa o **número** (id) do vértice no arquivo.

O id é como um nome fixo: ele nunca muda, nem quando o grafo é salvo. Quando você apaga um vértice, sobra um buraco na numeração (0, 1, 2, 5...), e isso é normal. Por isso, para percorrer todos os vértices, use a posição (`get_vertex(i)` de 1 a `get_vertex_size()`), e use o id para apontar um vértice específico, como no parâmetro `start`.

**Marcar o começo:**

```lua
local current = start
current:set_state(State.ACTIVE)
local visited = 1
app:log("#Starting at vertex " .. current:get_id())
```

O `#` no começo da mensagem é o símbolo do log (seção 3).

**O passeio.** Para cada vértice, olhamos suas arestas, uma por uma, procurando um vizinho ainda amarelo (`State.NONE`):

```lua
while not app:is_stopped() do
    local next_vertex, next_edge = nil, nil

    for i = 1, current:get_out_edge_size() do
        local edge = current:get_out_edge(i)
        local neighbour = current:get_adjacent(edge)
        if neighbour:get_state() == State.NONE then
            neighbour:set_state(State.TESTING) -- mostra o candidato
            app:step()                         -- pausa, conforme a velocidade
            next_vertex, next_edge = neighbour, edge
            break
        end
    end

    if not next_vertex then
        break -- travou: todos os vizinhos já foram visitados
    end

    next_edge:set_state(State.ACTIVE)
    next_vertex:set_state(State.ACTIVE)
    current = next_vertex
    visited = visited + 1
    app:log("$Moved to vertex " .. current:get_id())
end
```

Três chamadas merecem atenção:

- **`get_out_edge`** dá as arestas que **saem** do vértice. Num grafo não dirigido, são todas; num dirigido, só as que seguem a seta. Assim o passeio funciona nos dois tipos. (`get_edge` dá todas, sem olhar a direção.)
- **`app:step()`** faz a pausa que permite **ver** o algoritmo trabalhar. Quanto menor a velocidade, maior a pausa. **Sem nenhum `step()`, o algoritmo roda inteiro de uma vez e você só vê o resultado.** Cada `step()` marca um momento que vale a pena ver, e é nele que o **Pausar** faz efeito. A regra: chame **depois de uma mudança visível**. Junte as mudanças que acontecem juntas (um vértice e a aresta que chega nele) antes de um único `step()`, e não chame em laços que só procuram, sem mudar cor nenhuma: a tela ficaria parada, parecendo travada.
- **`app:is_stopped()`** fica verdadeiro quando alguém aperta **Parar**. Se o laço não pergunta, o Grafuria interrompe o algoritmo à força, no meio do que estiver fazendo. Perguntando, o seu algoritmo pode terminar direito: escrever no log até onde chegou, por exemplo.

**O resultado:**

```lua
local total = app:get_vertex_size()
app:log("#Visited " .. visited .. " of " .. total .. " vertices.")
app:set_solved(visited == total)
```

O `set_solved` decide se aparece **✓ Resolvido** ou **✗ Não resolvido**.

### Rodando

1. Abra `cube.json`.
2. Escolha o algoritmo `walk`.
3. Aperte **Executar** algumas vezes. Cada vez começa num vértice sorteado.

![O passeio visitou os 8 vértices do cubo](img/pt/walk.png)

Às vezes ele visita os 8 vértices, às vezes trava antes. É o preço de ser guloso.

**Para mudar o algoritmo**, edite o arquivo no seu editor preferido, salve e aperte **Executar** de novo. O Grafuria lê o arquivo a cada execução.

### Dois-pontos, não ponto

Repare que os métodos são chamados com **dois-pontos**: `vertex:get_id()`, e não `vertex.get_id()`.

Em Lua, o `:` entrega o próprio objeto ao método. Com `.`, o método é chamado "sem dono" e não sabe de qual vértice se trata. É o erro mais comum de quem começa em Lua, e o Grafuria avisa com uma mensagem clara:

```
walk/main.lua:15: Vertex method called without the object: use ':' as in vertex:get_id()
```

E lembre: em Lua, as posições começam em **1**. `app:get_vertex(1)` é o primeiro vértice; `app:get_vertex(0)` não existe e devolve `nil`.

### Parâmetros

O arquivo `params.json` guarda os parâmetros. Cada parâmetro tem o seu `value`:

```json
{
    "start": {"value": -1}
}
```

O algoritmo lê com `app:get_var("start")`, que devolve só o valor. Troque o `-1` por um id de vértice (por exemplo `1`) e o passeio sempre começa nele.

Um parâmetro numérico pode ganhar limites, com `min` e `max` (os dois juntos):

```json
{
    "cycle": {"value": true},
    "deep": {"value": 7, "min": 1, "max": 20}
}
```

Se o arquivo tiver algo errado (um valor fora dos limites, um campo com nome trocado), o Grafuria avisa qual parâmetro e o que está errado.

No painel **Parâmetros**, cada parâmetro vira um controle:

- `true`/`false`: uma caixa de marcar.
- número com `min` e `max`: um controle deslizante entre os limites.
- outro número: uma caixa de número.
- texto: uma caixa de texto.

A mudança vale a partir do próximo **Executar** (se o algoritmo estiver rodando, a execução atual continua com os valores antigos). O servidor confere cada valor: fora dos limites, ou fracionário quando os limites são inteiros, ele recusa e avisa na barra de status.

O que você muda ali **não altera o arquivo**: um `•` ao lado do nome mostra o que está diferente do `params.json`. Dois botões cuidam disso:

- **Restaurar**: volta aos valores do `params.json`.
- **Salvar como padrão**: grava os valores atuais no `params.json` (mantendo a ordem e os limites).

Trocar de algoritmo também descarta as mudanças que não foram salvas.

### A descrição e a conferência

O arquivo `algorithm.json` fala **sobre** o algoritmo (o `params.json` fala dos parâmetros). O do passeio é assim:

```json
{
    "description": "The greedy walk of the Grafuria tutorial: ...",
    "check": "hamiltonian"
}
```

- `description` aparece no botão **ⓘ**, ao lado da lista de algoritmos. Escreva ali o que o algoritmo faz e, se for o caso, como citá-lo.
- `"check": "hamiltonian"` pede que, no fim de cada execução, o resumo confira se as arestas pretas formam um ciclo ou caminho hamiltoniano. Deixe de fora se o seu algoritmo não é sobre isso: o Dijkstra, por exemplo, não pede, porque um caminho mínimo não é um ciclo.

Os dois são opcionais. Um campo com o nome errado (como `"descripton"`) é recusado e avisado quando você escolhe o algoritmo, para o erro não passar despercebido.

---

## 6. Exercícios

**1. Caminho ou ciclo?**
Rode o passeio várias vezes no `petersen.json`. Às vezes ele diz **✓ Resolvido**. Mas o grafo de Petersen **não tem ciclo hamiltoniano**! O passeio encontra *caminhos*, não *ciclos*.
Mude o final do `main.lua` para só considerar resolvido se, além de visitar todos, o último vértice for vizinho do primeiro. Dica: `current:is_connected(start)`.

**2. Uma escolha melhor**
Em vez do primeiro vizinho livre, vá para o vizinho livre que tem **menos vizinhos livres** (a regra de Warnsdorff, famosa no problema do passeio do cavalo).
Compare as duas versões no `knight-4x4.json`.

**3. Medir o tempo**
Meça quanto tempo o passeio leva e informe com `app:set_execution_time(segundos)`. O tempo aparece no status.
Dica: `os.clock()` devolve o tempo de processador em segundos.

**4. Voltar atrás**
Quando o passeio trava, ele desiste. E se voltasse um passo e tentasse outro vizinho? Isso é **backtracking**.
Depois de tentar, compare com `algorithms/hamilton-brute/main.lua`.

**Para comparar versões com muitas execuções**, o Grafuria roda sem janela e gera uma tabela:

```sh
./grafuria --headless graph=graphs/knight-4x4.json algorithm=algorithms/walk runs=100 seed=1
```

---

## 7. Referência rápida

### `app`

| Método | O que faz |
|---|---|
| `log(texto)` | escreve no log (o primeiro caractere é o símbolo) |
| `step()` | marca um momento para ver: pausa conforme a velocidade; chame depois de cada mudança visível (sem ele, só aparece o resultado) |
| `is_stopped()` | verdadeiro se apertaram **Parar** |
| `set_solved(bool)` | informa se resolveu |
| `set_execution_time(segundos)` | informa o tempo gasto |
| `get_var(nome)` | lê um parâmetro do `params.json` |
| `get_vertex_size()` | número de vértices |
| `get_vertex(posição)` | vértice pela posição, de 1 a n |
| `get_vertex_by_id(id)` | vértice pelo id do arquivo |
| `is_directed()` | verdadeiro se o grafo é dirigido |

### Vértice

| Método | O que faz |
|---|---|
| `get_id()`, `get_name()` | id e nome |
| `get_x()`, `get_y()` | posição |
| `get_state()`, `set_state(estado)` | lê ou muda o estado (a cor) |
| `get_edge_size()` | número de arestas |
| `get_edge(posição)` | aresta pela posição, de 1 a n (todas, sem olhar a direção) |
| `get_out_edge_size()`, `get_out_edge(posição)` | só as que **saem** (num grafo não dirigido, todas) |
| `get_in_edge_size()`, `get_in_edge(posição)` | só as que **chegam** (num grafo não dirigido, todas) |
| `get_adjacent(aresta)` | o vértice do outro lado da aresta |
| `get_edge_to(vértice)` | a aresta **deste** vértice até o outro (num dirigido, segue a seta), ou nada |
| `is_connected(vértice)` | verdadeiro se há aresta entre os dois, em qualquer direção |
| `get_active_edge_size()` | quantas arestas estão em `ACTIVE` |
| `set_var(nome, valor)`, `get_var(nome)` | anotações suas no vértice (apagadas a cada execução) |

### Aresta

| Método | O que faz |
|---|---|
| `get_id()` | id |
| `get_a()`, `get_b()` | os dois vértices (num dirigido, a seta vai de `a` para `b`) |
| `get_adjacent(vértice)` | o vértice do outro lado |
| `get_state()`, `set_state(estado)` | lê ou muda o estado |
| `get_weight()`, `set_weight(peso)` | lê ou muda o peso |

---

## 8. Quando algo dá errado

- **"Escolha um grafo e um algoritmo primeiro."**: falta escolher o grafo ou o algoritmo.
- **Erro no algoritmo**: a mensagem aparece no log, em itálico, com o arquivo e a linha do problema.
- **"method called without the object: use ':'"**: troque `.` por `:` na chamada (`vertex:get_id()`).
- **`nil` inesperado**: confira as posições. Em Lua, elas começam em 1.
- **Meu algoritmo não aparece na lista**: ele precisa ser uma pasta dentro de `algorithms/`, com um arquivo `main.lua`. Depois, recarregue a página.
- **`module x not found`**: o `require "x"` procura `x.lua` só na pasta do próprio algoritmo.
- **Mudei o código e nada mudou**: salve o arquivo e aperte **Executar** de novo.
- **A porta 8765 está ocupada**: o Grafuria usa a próxima livre. O endereço certo aparece no terminal.

A referência completa está no [README do projeto](https://github.com/saulopz/grafuria#readme).
