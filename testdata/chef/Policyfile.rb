name 'base'
default_source :supermarket
default_source :chef_server, 'https://chef.example.test/organizations/acme'
run_list 'company_base::default', 'ntp'

cookbook 'apt', '~> 7.0'
cookbook 'ntp', '<= 1.0.0'
cookbook 'company_base', git: 'https://github.com/example/company_base.git', tag: 'v2.0.0'
cookbook 'local_users', path: 'cookbooks/local_users'
cookbook 'dynamic', node['dynamic_version']
cookbook 'after_dynamic', '>= 2.0'
