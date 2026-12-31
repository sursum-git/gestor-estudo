package main

import "time"

func (a *app) markStudyAlertRead(u identity, id int) error {
	if err := a.authorizeResponsible(u); err != nil {
		return err
	}
	if id < 1 {
		return invalidService("Aviso inválido")
	}
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	res, err := a.db.Exec(`UPDATE estudo_avisos SET lido_em=? WHERE id=? AND usuario=? AND ativo=1 AND lido_em='' AND (usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=estudo_avisos.usuario AND x.filho=estudo_avisos.filho AND u.ativo=1 AND u.perfil='Responsável' AND u.versao=?))`, time.Now().UTC().Format(time.RFC3339), id, u.ID, u.Version)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return missingService()
	}
	return nil
}

func (a *app) listStudyAlerts(u identity) ([]studyAlert, error) {
	if err := a.authorizeResponsible(u); err != nil {
		return nil, err
	}
	rs, err := a.db.Query(`SELECT av.id,av.texto,av.filho FROM estudo_avisos av JOIN agenda i ON i.id=av.agenda WHERE av.usuario=? AND av.ativo=1 AND av.lido_em='' AND i.estado IN ('Pendente','Em andamento') AND (av.usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=av.usuario AND x.filho=av.filho AND u.ativo=1 AND u.perfil='Responsável' AND u.versao=?)) ORDER BY av.id DESC`, u.ID, u.Version)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	alerts := []studyAlert{}
	for rs.Next() {
		var alert studyAlert
		if err = rs.Scan(&alert.ID, &alert.Text, &alert.Child); err != nil {
			return nil, err
		}
		alerts = append(alerts, alert)
	}
	return alerts, rs.Err()
}
