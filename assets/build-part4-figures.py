"""第 15 章插图：图 15-1 提交边界与结果不明的恢复。第 14 章插图改由 build-ch14-figures.py 生成。"""
from figlib import Figure, chip


def submit_boundary():
    f = Figure(1000, 600, '图 15-1 提交边界与结果不明的恢复',
               '采购草稿经校验、必要审批与执行前核对后才能提交；条件变化时回到审批。提交结果不明时先查询与对账：'
               '已创建则进入结果核验，确认未创建且可安全重试才按同一操作标识重试，无法确认时交给人工。',
               label='图 15-1｜提交边界与结果不明的恢复')
    W, G = 210, 30
    xs = [40 + i * (W + G) for i in range(4)]
    r1 = [('需求理解', ['规格、数量、项目'], 'model'), ('草稿与校验', ['目录、权限、预算'], 'code'),
          ('必要审批', ['绑定草稿版本'], 'human'), ('执行前核对', ['商品、金额、条件'], 'code')]
    top = [f.card(x, 112, W, t, l, kind=k, badge=i + 1, h=84, align='left') for i, (x, (t, l, k)) in enumerate(zip(xs, r1))]
    for p, q in zip(top, top[1:]):
        f.arrow((p['r'] + 4, p['cy']), (q['x'] - 8, q['cy']), style='main')
    f.arrow((top[3]['cx'], top[3]['y'] - 4), (top[3]['cx'], 80), (top[2]['cx'], 80), (top[2]['cx'], top[2]['y'] - 8),
            style='loop', label='条件变化：重新审批', at=((top[2]['cx'] + top[3]['cx']) / 2, 72))
    sub = f.card(xs[3], 270, W, '提交', ['携带操作标识'], kind='external', badge=5, h=84, align='left')
    ver = f.card(xs[2], 270, W, '结果核验', ['按业务记录确认'], kind='code', badge=6, h=84, align='left')
    done = f.card(xs[1], 270, W, '完成', ['记录订单号'], kind='state', badge=7, h=84, align='left')
    f.arrow((top[3]['cx'], top[3]['b'] + 4), (sub['cx'], sub['y'] - 8), style='main')
    f.arrow((sub['x'] - 4, sub['cy']), (ver['r'] + 8, ver['cy']), style='main')
    f.arrow((ver['x'] - 4, ver['cy']), (done['r'] + 8, done['cy']), style='ok')
    unk = f.card(xs[3], 440, W, '结果不明', ['超时或页面无反馈'], kind='risk', h=84)
    rec = f.card(xs[2], 440, W, '查询与对账', ['按操作标识或订单号'], kind='code', h=84)
    hum = f.card(xs[0], 440, W, '人工接手', ['附带已知事实'], kind='human', h=84)
    f.arrow((sub['cx'] + 60, sub['b'] + 4), (unk['cx'] + 60, unk['y'] - 8), style='fail', label='超时', at=(sub['cx'] + 60, (sub['b'] + unk['y']) / 2 + 6))
    f.arrow((unk['x'] - 4, unk['cy']), (rec['r'] + 8, rec['cy']), style='main')
    f.arrow((rec['cx'], rec['y'] - 4), (ver['cx'], ver['b'] + 8), style='ok', label='已创建', at=(rec['cx'] - 50, (rec['y'] + ver['b']) / 2 + 6))
    f.arrow((rec['r'] - 30, rec['y'] - 4), (rec['r'] - 30, (rec['y'] + ver['b']) / 2), (sub['cx'] - 40, (rec['y'] + ver['b']) / 2),
            (sub['cx'] - 40, sub['b'] + 8), style='loop')
    f.pill((rec['r'] - 30 + sub['cx'] - 40) / 2, (rec['y'] + ver['b']) / 2 + 6, '未创建：重试', '#475569')
    f.arrow((rec['x'] - 4, rec['cy']), (hum['r'] + 8, hum['cy']), style='fail', label='无法确认', at=((rec['x'] + hum['r']) / 2, rec['cy'] - 14))
    f.legend(36, 576, ['model', 'code', 'human', 'external', 'state', 'risk'])
    f.save('15-submit-boundary.svg')


if __name__ == '__main__':
    submit_boundary()
