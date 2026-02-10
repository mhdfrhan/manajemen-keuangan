const api={overview:'/api/overview',tx:'/api/transactions',budgets:'/api/budgets',goals:'/api/goals',reset:'/api/reset'};
const $=s=>document.querySelector(s); const $$=s=>document.querySelectorAll(s);
const fmt=new Intl.NumberFormat('id-ID',{style:'currency',currency:'IDR',maximumFractionDigits:0});
let modalAction=null,cashflowChart,categoryChart,budgetChart;

async function fetchJSON(url,opts={}){const r=await fetch(url,{headers:{'Content-Type':'application/json'},...opts});if(!r.ok) throw new Error(await r.text()||'Terjadi kesalahan');if(r.status===204)return null;return r.json();}
function openConfirm(title,msg,action){if(!$('#confirmModal'))return;$('#modalTitle').textContent=title;$('#modalMsg').textContent=msg;modalAction=action;$('#confirmModal').classList.remove('hidden');}
function wireModal(){if(!$('#confirmModal'))return;$('#cancelModal').onclick=()=>$('#confirmModal').classList.add('hidden');$('#confirmModalBtn').onclick=async()=>{try{if(modalAction)await modalAction();}catch(e){alert(e.message)}finally{$('#confirmModal').classList.add('hidden');modalAction=null;}};}

function renderBudgetList(status){if(!$('#budgetList'))return;$('#budgetList').innerHTML=status.map(b=>`<div class="item"><strong>${b.category}</strong><div class="muted">${fmt.format(b.spent)} / ${fmt.format(b.limit)} (${b.usage.toFixed(1)}%)</div><div class="progress"><span style="width:${Math.min(100,b.usage)}%"></span></div></div>`).join('');}
function renderGoals(goals){if(!$('#goalsList'))return;$('#goalsList').innerHTML=goals.map(g=>{const p=Math.min(100,(g.current/g.target*100)||0);return `<div class="item"><strong>${g.name}</strong><div>${fmt.format(g.current)} / ${fmt.format(g.target)} (${p.toFixed(1)}%)</div><div class="muted">Target: ${g.targetDate} • ${g.description||'-'}</div><div class="progress"><span style="width:${p}%"></span></div></div>`}).join('');}

async function loadDashboard(){const o=await fetchJSON(api.overview);$('#incomeVal').textContent=fmt.format(o.totalIncome);$('#expenseVal').textContent=fmt.format(o.totalExpense);$('#balanceVal').textContent=fmt.format(o.balance);$('#savingsRateVal').textContent=`${o.savingsRate.toFixed(2)}%`;
renderBudgetList(o.budgetStatus);
$('#recentList').innerHTML=o.recent.map(tx=>`<div class="item"><strong>${tx.description}</strong><div class="muted">${tx.date} • ${tx.category}</div><div><span class="badge ${tx.type}">${tx.type}</span> ${fmt.format(tx.amount)}</div></div>`).join('');

cashflowChart?.destroy(); cashflowChart=new Chart($('#cashflowChart'),{type:'line',data:{labels:o.monthlySummary.map(x=>x.month),datasets:[{label:'Pemasukan',data:o.monthlySummary.map(x=>x.income),borderColor:'#30b777',tension:.35},{label:'Pengeluaran',data:o.monthlySummary.map(x=>x.expense),borderColor:'#f16a78',tension:.35},{label:'Net',data:o.monthlySummary.map(x=>x.net),borderColor:'#6f8eff',tension:.35}]}});
categoryChart?.destroy(); categoryChart=new Chart($('#categoryChart'),{type:'doughnut',data:{labels:Object.keys(o.expenseByCategory),datasets:[{data:Object.values(o.expenseByCategory),backgroundColor:['#6f8eff','#f16a78','#ffbe73','#72dec8','#9c8bff']}]}});
budgetChart?.destroy(); budgetChart=new Chart($('#budgetChart'),{type:'bar',data:{labels:o.budgetStatus.map(x=>x.category),datasets:[{label:'Terpakai',data:o.budgetStatus.map(x=>x.spent),backgroundColor:'#8ea7ff'},{label:'Limit',data:o.budgetStatus.map(x=>x.limit),backgroundColor:'#e0e8ff'}]}});
$('#resetBtn').onclick=()=>openConfirm('Reset data demo?','Semua data akan kembali ke seed awal.',async()=>{await fetchJSON(api.reset,{method:'POST'});await loadDashboard();});
}

async function loadTransactions(){const txs=await fetchJSON(api.tx);$('#txBody').innerHTML=txs.map(tx=>`<tr><td>${tx.date}</td><td><span class="badge ${tx.type}">${tx.type}</span></td><td>${tx.category}</td><td>${tx.description}</td><td>${fmt.format(tx.amount)}</td><td><button class="btn danger" data-del="${tx.id}">Hapus</button></td></tr>`).join('');
$$('[data-del]').forEach(b=>b.onclick=()=>openConfirm('Hapus transaksi?','Data tidak bisa dikembalikan.',async()=>{await fetchJSON(`${api.tx}/${b.dataset.del}`,{method:'DELETE'});await loadTransactions();}));
$('#txForm').onsubmit=async e=>{e.preventDefault();const f=new FormData(e.target);await fetchJSON(api.tx,{method:'POST',body:JSON.stringify({type:f.get('type'),category:f.get('category'),description:f.get('description'),amount:Number(f.get('amount')),date:f.get('date')})});e.target.reset();await loadTransactions();};
}

async function loadBudgets(){const [budgets,overview]=await Promise.all([fetchJSON(api.budgets),fetchJSON(api.overview)]);renderBudgetList(overview.budgetStatus);$('#budgetForm').onsubmit=async e=>{e.preventDefault();const f=new FormData(e.target);await fetchJSON(api.budgets,{method:'POST',body:JSON.stringify({category:f.get('category'),limit:Number(f.get('limit'))})});e.target.reset();await loadBudgets();};}

async function loadGoals(){const goals=await fetchJSON(api.goals);renderGoals(goals);$('#goalForm').onsubmit=async e=>{e.preventDefault();const f=new FormData(e.target);await fetchJSON(api.goals,{method:'POST',body:JSON.stringify({name:f.get('name'),target:Number(f.get('target')),current:Number(f.get('current')),targetDate:f.get('targetDate'),description:f.get('description')})});e.target.reset();await loadGoals();};}

(async function init(){wireModal();const p=document.body.dataset.page;try{if(p==='dashboard')await loadDashboard();if(p==='transactions')await loadTransactions();if(p==='budgets')await loadBudgets();if(p==='goals')await loadGoals();}catch(e){alert(e.message);}})();
